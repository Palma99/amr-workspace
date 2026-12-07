package workspace

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const gitignoreStart = "# amr-workspace:start (managed: regenerated from the registered repositories)"
const gitignoreEnd = "# amr-workspace:end"

// gitignorePatterns excludes machine-local files and every shared repository:
// they have their own history and must not enter the workspace's. Local
// repositories go in .git/info/exclude instead, so .gitignore stays the same
// for every member of the team.
func gitignorePatterns(config Config) []string {
	patterns := append([]string{"/" + localConfigFile, "/" + localIndexFile, "/repositories/"}, repositoryPatterns(config.Repositories, false)...)
	for _, excluded := range config.ExcludedRepositories {
		patterns = append(patterns, "/"+gitignoreEscape(path.Clean(excluded))+"/")
	}
	return patterns
}

func repositoryPatterns(repos []Repository, local bool) []string {
	var patterns []string
	for _, repo := range filterLocal(repos, local) {
		clean := path.Clean(repo.Path)
		if clean == "repositories" || strings.HasPrefix(clean, "repositories/") {
			continue
		}
		patterns = append(patterns, "/"+gitignoreEscape(clean)+"/")
	}
	return patterns
}

// gitignoreEscape quotes the characters gitignore treats as patterns.
// Patterns start with "/", so a leading "#" or "!" needs no escaping.
func gitignoreEscape(value string) string {
	value = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(value)
	if trimmed := strings.TrimRight(value, " "); trimmed != value {
		value = trimmed + strings.Repeat(`\ `, len(value)-len(trimmed))
	}
	return value
}

func renderGitignore(config Config, old fileState) ([]byte, error) {
	managed := gitignoreStart + "\n" + strings.Join(gitignorePatterns(config), "\n") + "\n" + gitignoreEnd
	updated, err := upsertManaged(string(old.data), managed, gitignoreStart, gitignoreEnd, ".gitignore")
	if err != nil {
		return nil, err
	}
	return []byte(updated), nil
}

// cleanGitignore removes the managed block; it returns found=false when absent.
func cleanGitignore(text string) (remaining string, found bool, err error) {
	return removeManaged(text, gitignoreStart, gitignoreEnd, ".gitignore")
}

func managedBounds(text, startMarker, endMarker, file string) (start, end int, err error) {
	start, end = strings.Index(text, startMarker), strings.Index(text, endMarker)
	if start < 0 && end < 0 {
		return -1, -1, nil
	}
	if start < 0 || end < start || strings.Count(text, startMarker) != 1 || strings.Count(text, endMarker) != 1 {
		return 0, 0, fmt.Errorf("invalid amr-workspace markers in %s: repair them first", file)
	}
	return start, end + len(endMarker), nil
}

func upsertManaged(text, managed, startMarker, endMarker, file string) (string, error) {
	start, end, err := managedBounds(text, startMarker, endMarker, file)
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

func removeManaged(text, startMarker, endMarker, file string) (string, bool, error) {
	start, end, err := managedBounds(text, startMarker, endMarker, file)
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

// prepareGitExclude manages a block in .git/info/exclude, the ignore file of
// this clone only, for local repositories outside repositories/. It returns
// nil when the workspace is not the root of a Git repository.
func prepareGitExclude(root string, config Config) (*pendingFile, error) {
	info, err := os.Lstat(filepath.Join(root, ".git"))
	if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, ".git", "info", "exclude")
	old, err := readState(path)
	if err != nil {
		return nil, err
	}
	patterns := repositoryPatterns(config.Repositories, true)
	var text string
	if len(patterns) == 0 {
		remaining, found, err := removeManaged(string(old.data), gitignoreStart, gitignoreEnd, ".git/info/exclude")
		if err != nil || !found {
			return nil, err
		}
		text = remaining
	} else {
		managed := gitignoreStart + "\n" + strings.Join(patterns, "\n") + "\n" + gitignoreEnd
		if text, err = upsertManaged(string(old.data), managed, gitignoreStart, gitignoreEnd, ".git/info/exclude"); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	return &pendingFile{path: path, old: old, data: []byte(text)}, nil
}

// planCleanTeamFiles prepares removing config.local.toml and the managed
// .gitignore block; the rest of .gitignore is kept.
func planCleanTeamFiles(root string) ([]integrationChange, error) {
	var changes []integrationChange
	localPath := filepath.Join(root, localConfigFile)
	if local, err := readState(localPath); err != nil {
		return nil, err
	} else if local.exists {
		changes = append(changes, integrationChange{
			result: IntegrationResult{File: localConfigFile, Action: IntegrationRemoved, Message: "repositories registered only on this machine"},
			apply:  func() error { return os.Remove(localPath) },
		})
	}
	localIndexPath := filepath.Join(root, localIndexFile)
	if local, err := readState(localIndexPath); err != nil {
		return nil, err
	} else if local.exists {
		changes = append(changes, integrationChange{
			result: IntegrationResult{File: localIndexFile, Action: IntegrationRemoved, Message: "generated index of local repositories"},
			apply:  func() error { return os.Remove(localIndexPath) },
		})
	}
	if exclude, err := prepareGitExclude(root, Config{}); err != nil {
		return nil, err
	} else if exclude != nil && exclude.changes() {
		changes = append(changes, integrationChange{
			result: IntegrationResult{File: ".git/info/exclude", Action: IntegrationUpdated, Message: "amr-workspace exclusions removed"},
			apply:  func() error { return atomicWrite(exclude.path, exclude.data, exclude.old.mode) },
		})
	}
	ignorePath := filepath.Join(root, ".gitignore")
	ignore, err := readState(ignorePath)
	if err != nil || !ignore.exists {
		return changes, err
	}
	remaining, found, err := cleanGitignore(string(ignore.data))
	if err != nil || !found {
		return changes, err
	}
	if strings.TrimSpace(remaining) == "" {
		changes = append(changes, integrationChange{
			result: IntegrationResult{File: ".gitignore", Action: IntegrationRemoved, Message: "only contained the amr-workspace exclusions"},
			apply:  func() error { return os.Remove(ignorePath) },
		})
	} else {
		changes = append(changes, integrationChange{
			result: IntegrationResult{File: ".gitignore", Action: IntegrationUpdated, Message: "amr-workspace exclusions removed; other rules preserved"},
			apply:  func() error { return atomicWrite(ignorePath, []byte(remaining), ignore.mode) },
		})
	}
	return changes, nil
}
