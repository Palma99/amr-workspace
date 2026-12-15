package workspace

import (
	"context"
	"crypto/sha256"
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
	patterns := append([]string{"/" + localConfigFile, "/AGENTS.md", "/repositories/"}, repositoryPatterns(config.Repositories, false)...)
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

// Git stores linked worktree metadata separately, but reads ignore rules
// from the common Git directory. Keep an independent block for each checkout.
func gitDirectories(root string) (string, string, error) {
	dir := filepath.Join(root, ".git")
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return dir, dir, nil
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("unexpected .git entry in %s", root)
	}
	paths, err := updateGit(context.Background(), root, "rev-parse", "--path-format=absolute", "--git-common-dir", "--absolute-git-dir")
	if err != nil {
		return "", "", err
	}
	common, actual, ok := strings.Cut(paths, "\n")
	if !ok || !filepath.IsAbs(common) || !filepath.IsAbs(actual) {
		return "", "", fmt.Errorf("invalid Git directories for %s", root)
	}
	return common, actual, nil
}

func prepareGitExclude(root string, config Config) (*pendingFile, error) {
	common, actual, err := gitDirectories(root)
	if err != nil || common == "" {
		return nil, err
	}
	start, end := gitignoreStart, gitignoreEnd
	if common != actual {
		prefix := fmt.Sprintf("# amr-worktree-%x:", sha256.Sum256([]byte(filepath.Base(actual))))
		start, end = prefix+"start", prefix+"end"
	}
	excludePath := filepath.Join(common, "info", "exclude")
	old, err := readState(excludePath)
	if err != nil {
		return nil, err
	}
	patterns := repositoryPatterns(config.Repositories, true)
	// A pattern ending in "/" ignores directories but never a symlink.
	// Keep personal link rules out of the team file, including for shared entries.
	for _, repo := range config.Repositories {
		clean := path.Clean(repo.Path)
		if strings.HasPrefix(clean, "repositories/") {
			continue
		}
		// unbind keeps the user's existing symlink. Continue ignoring it while present.
		info, err := os.Lstat(filepath.Join(root, clean))
		if repo.Type == "symlink" || (err == nil && info.Mode()&os.ModeSymlink != 0) {
			patterns = append(patterns, "/"+gitignoreEscape(clean))
		}
	}
	for _, excluded := range config.LocalExcludedRepositories {
		patterns = append(patterns, "/"+gitignoreEscape(path.Clean(excluded))+"/")
	}
	var text string
	if len(patterns) == 0 {
		remaining, found, err := removeManaged(string(old.data), start, end, ".git/info/exclude")
		if err != nil || !found {
			return nil, err
		}
		text = remaining
	} else {
		managed := start + "\n" + strings.Join(patterns, "\n") + "\n" + end
		if text, err = upsertManaged(string(old.data), managed, start, end, ".git/info/exclude"); err != nil {
			return nil, err
		}
	}
	return &pendingFile{path: excludePath, createParent: true, old: old, data: []byte(text)}, nil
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
