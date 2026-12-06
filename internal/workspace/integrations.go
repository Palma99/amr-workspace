package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// errSameAsIndex reports that the integration file is agents.md itself.
var errSameAsIndex = errors.New("same file as agents.md")

const sameAsIndexMessage = "same file as agents.md on this case-insensitive file system"

const integrationStart = "<!-- amr-workspace:integration:start -->"
const integrationEnd = "<!-- amr-workspace:integration:end -->"

// integration describes the instruction file an agent tool reads at the
// workspace root, and the line that makes it load agents.md.
type integration struct {
	name, file, line, tools string
}

var integrations = []integration{
	{
		name: "agents", file: "AGENTS.md", tools: "Codex, Cursor, GitHub Copilot and other AGENTS.md readers",
		line: "Read [agents.md](agents.md) before working in this workspace: it indexes the repositories and explains how to select them.",
	},
	// Claude Code and Gemini CLI expand @path imports in their memory files.
	{name: "claude", file: "CLAUDE.md", tools: "Claude Code", line: "@agents.md"},
	{name: "gemini", file: "GEMINI.md", tools: "Gemini CLI", line: "@./agents.md"},
}

func findIntegration(name string) (integration, bool) {
	for _, item := range integrations {
		if item.name == name {
			return item, true
		}
	}
	return integration{}, false
}

// IntegrationNames lists the supported integrations.
func IntegrationNames() []string {
	names := make([]string, len(integrations))
	for i, item := range integrations {
		names[i] = item.name
	}
	return names
}

// IntegrationInfo describes a supported integration for help and listings.
type IntegrationInfo struct {
	Name, File, Tools string
	Enabled           bool
}

type IntegrationAction string

const (
	IntegrationCreated   IntegrationAction = "created"
	IntegrationUpdated   IntegrationAction = "updated"
	IntegrationUnchanged IntegrationAction = "unchanged"
	IntegrationRemoved   IntegrationAction = "removed"
	IntegrationKept      IntegrationAction = "kept"
)

type IntegrationResult struct {
	Name, File, Message string
	Action              IntegrationAction
}

// integrationChange is a planned file change; apply is nil when nothing changes.
type integrationChange struct {
	result IntegrationResult
	apply  func() error
}

func block(item integration) string {
	return integrationStart + "\n" + item.line + "\n" + integrationEnd
}

// planEnable inspects the integration file and prepares the change that makes
// it load agents.md, without modifying the workspace.
func planEnable(root string, item integration) (integrationChange, error) {
	path := filepath.Join(root, item.file)
	result := IntegrationResult{Name: item.name, File: item.file}
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		result.Action = IntegrationCreated
		if item.name == "agents" {
			// A link keeps one source of truth where file names are case-sensitive.
			result.Message = "symbolic link to agents.md"
			return integrationChange{result, func() error {
				err := os.Symlink("agents.md", path)
				// agents.md may have been written after planning, on a file
				// system where it is the same file as AGENTS.md.
				if errors.Is(err, fs.ErrExist) {
					if same, sameErr := sameAsIndex(root, path); sameErr == nil && same {
						return errSameAsIndex
					}
				}
				return err
			}}, nil
		}
		result.Message = "imports agents.md"
		data := []byte(block(item) + "\n")
		return integrationChange{result, func() error { return atomicWrite(path, data, 0644) }}, nil
	case err != nil:
		return integrationChange{}, err
	case info.Mode()&os.ModeSymlink != 0:
		if target, err := os.Readlink(path); err == nil && target == "agents.md" && item.name == "agents" {
			result.Action, result.Message = IntegrationUnchanged, "symbolic link to agents.md"
			return integrationChange{result: result}, nil
		}
		return integrationChange{}, fmt.Errorf("%s is a symbolic link not managed by amr-workspace: remove it or point it to agents.md", item.file)
	case !info.Mode().IsRegular():
		return integrationChange{}, fmt.Errorf("expected a regular file: %s", path)
	}
	if same, err := sameAsIndex(root, path); err != nil {
		return integrationChange{}, err
	} else if same {
		result.Action, result.Message = IntegrationUnchanged, sameAsIndexMessage
		return integrationChange{result: result}, nil
	}
	state, err := readState(path)
	if err != nil {
		return integrationChange{}, err
	}
	updated, err := upsertBlock(string(state.data), block(item), item.file)
	if err != nil {
		return integrationChange{}, err
	}
	if updated == string(state.data) {
		result.Action, result.Message = IntegrationUnchanged, "imports agents.md"
		return integrationChange{result: result}, nil
	}
	result.Action, result.Message = IntegrationUpdated, "managed block added; existing instructions preserved"
	return integrationChange{result, func() error { return atomicWrite(path, []byte(updated), state.mode) }}, nil
}

// planDisable prepares removing what planEnable adds, keeping user content.
func planDisable(root string, item integration) (integrationChange, error) {
	path := filepath.Join(root, item.file)
	result := IntegrationResult{Name: item.name, File: item.file, Action: IntegrationKept}
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		result.Message = "not present"
		return integrationChange{result: result}, nil
	case err != nil:
		return integrationChange{}, err
	case info.Mode()&os.ModeSymlink != 0:
		if target, err := os.Readlink(path); err == nil && target == "agents.md" && item.name == "agents" {
			result.Action, result.Message = IntegrationRemoved, "symbolic link to agents.md"
			return integrationChange{result, func() error { return os.Remove(path) }}, nil
		}
		result.Message = "symbolic link not managed by amr-workspace"
		return integrationChange{result: result}, nil
	case !info.Mode().IsRegular():
		result.Message = "not a regular file"
		return integrationChange{result: result}, nil
	}
	if same, err := sameAsIndex(root, path); err != nil {
		return integrationChange{}, err
	} else if same {
		result.Message = "same file as agents.md"
		return integrationChange{result: result}, nil
	}
	state, err := readState(path)
	if err != nil {
		return integrationChange{}, err
	}
	remaining, found, err := removeBlock(string(state.data), item.file)
	if err != nil {
		return integrationChange{}, err
	}
	if !found {
		result.Message = "no amr-workspace content"
		return integrationChange{result: result}, nil
	}
	if strings.TrimSpace(remaining) == "" {
		result.Action, result.Message = IntegrationRemoved, "only contained the amr-workspace import"
		return integrationChange{result, func() error { return os.Remove(path) }}, nil
	}
	result.Action, result.Message = IntegrationUpdated, "managed block removed; other instructions preserved"
	return integrationChange{result, func() error { return atomicWrite(path, []byte(remaining), state.mode) }}, nil
}

func sameAsIndex(root, path string) (bool, error) {
	file, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	index, err := os.Stat(filepath.Join(root, "agents.md"))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(file, index), nil
}

func blockBounds(text, file string) (start, end int, err error) {
	start, end = strings.Index(text, integrationStart), strings.Index(text, integrationEnd)
	if start < 0 && end < 0 {
		return -1, -1, nil
	}
	if start < 0 || end < start || strings.Count(text, integrationStart) != 1 || strings.Count(text, integrationEnd) != 1 {
		return 0, 0, fmt.Errorf("invalid amr-workspace integration markers in %s: repair them first", file)
	}
	return start, end + len(integrationEnd), nil
}

func upsertBlock(text, managed, file string) (string, error) {
	start, end, err := blockBounds(text, file)
	if err != nil {
		return "", err
	}
	if start >= 0 {
		return text[:start] + managed + text[end:], nil
	}
	if strings.TrimSpace(text) == "" {
		return managed + "\n", nil
	}
	return strings.TrimRight(text, "\n") + "\n\n" + managed + "\n", nil
}

func removeBlock(text, file string) (string, bool, error) {
	start, end, err := blockBounds(text, file)
	if err != nil || start < 0 {
		return text, false, err
	}
	before, after := strings.TrimRight(text[:start], "\n"), strings.TrimLeft(text[end:], "\n")
	switch {
	case before == "":
		return after, true, nil
	case after == "":
		return before + "\n", true, nil
	default:
		return before + "\n\n" + after, true, nil
	}
}

// planIntegrations prepares enabling every named integration.
func planIntegrations(root string, names []string) ([]integrationChange, error) {
	changes := make([]integrationChange, 0, len(names))
	for _, name := range names {
		item, ok := findIntegration(name)
		if !ok {
			return nil, fmt.Errorf("unsupported integration %q: use %s", name, strings.Join(IntegrationNames(), ", "))
		}
		change, err := planEnable(root, item)
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	return changes, nil
}

// applyIntegrations writes the planned changes and reports each result.
func applyIntegrations(changes []integrationChange, report func(IntegrationResult) error) error {
	var errs []error
	for _, change := range changes {
		if change.apply != nil {
			if err := change.apply(); errors.Is(err, errSameAsIndex) {
				change.result.Action, change.result.Message = IntegrationUnchanged, sameAsIndexMessage
			} else if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", change.result.File, err))
				continue
			}
		}
		if report != nil {
			if err := report(change.result); err != nil {
				return err
			}
		}
	}
	return errors.Join(errs...)
}

// IntegrateOptions selects integrations to enable or disable.
type IntegrateOptions struct {
	Enable, Disable []string
}

// Integrate updates the enabled integrations in config.toml and synchronizes
// their files. With no changes it re-creates the files of enabled integrations.
func Integrate(ctx context.Context, start string, options IntegrateOptions, report func(IntegrationResult) error) error {
	root, err := Find(start)
	if err != nil {
		return err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	enable, disable := normalizeIntegrations(options.Enable), normalizeIntegrations(options.Disable)
	for _, name := range append(slices.Clone(enable), disable...) {
		if _, ok := findIntegration(name); !ok {
			return fmt.Errorf("unsupported integration %q: use %s", name, strings.Join(IntegrationNames(), ", "))
		}
	}
	for _, name := range enable {
		if slices.Contains(disable, name) {
			return fmt.Errorf("integration %q cannot be both enabled and removed", name)
		}
	}
	config.Integrations = normalizeIntegrations(slices.DeleteFunc(append(config.Integrations, enable...), func(name string) bool {
		return slices.Contains(disable, name)
	}))
	// Plan everything before writing, so that a conflict changes nothing.
	changes, err := planIntegrations(root, config.Integrations)
	if err != nil {
		return err
	}
	for _, name := range disable {
		item, _ := findIntegration(name)
		change, err := planDisable(root, item)
		if err != nil {
			return err
		}
		changes = append(changes, change)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := saveWorkspace(root, config); err != nil {
		return err
	}
	return applyIntegrations(changes, report)
}

// Integrations reports every supported integration and whether it is enabled.
func Integrations(start string) ([]IntegrationInfo, error) {
	root, err := Find(start)
	if err != nil {
		return nil, err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return nil, err
	}
	infos := make([]IntegrationInfo, len(integrations))
	for i, item := range integrations {
		infos[i] = IntegrationInfo{Name: item.name, File: item.file, Tools: item.tools, Enabled: slices.Contains(config.Integrations, item.name)}
	}
	return infos, nil
}

// planCleanIntegrations prepares removing amr-workspace content from every
// supported integration file, enabled or not; untouched files are omitted.
func planCleanIntegrations(root string) ([]integrationChange, error) {
	var changes []integrationChange
	for _, item := range integrations {
		change, err := planDisable(root, item)
		if err != nil {
			return nil, err
		}
		if change.apply != nil {
			changes = append(changes, change)
		}
	}
	return changes, nil
}
