package workspace

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// exclusionPath accepts literal workspace-relative paths, never globs or the root.
func exclusionPath(reference string) (string, error) {
	if strings.TrimSpace(reference) == "" || !filepath.IsLocal(reference) || path.Clean(reference) == "." || strings.ContainsAny(reference, "\\\n\r*?[") {
		return "", fmt.Errorf("invalid exclusion %q: use a literal workspace-relative path below the workspace root", reference)
	}
	return path.Clean(reference), nil
}

func isExcluded(repository string, excluded []string) bool {
	repository = path.Clean(repository)
	for _, prefix := range excluded {
		prefix = path.Clean(prefix)
		if repository == prefix || strings.HasPrefix(repository, prefix+"/") {
			return true
		}
	}
	return false
}

func addExclusion(config *Config, excluded string) {
	config.ExcludedRepositories = append(config.ExcludedRepositories, excluded)
	slices.Sort(config.ExcludedRepositories)
	config.ExcludedRepositories = slices.Compact(config.ExcludedRepositories)
	config.Repositories = slices.DeleteFunc(config.Repositories, func(repo Repository) bool {
		return isExcluded(repo.Path, config.ExcludedRepositories)
	})
}

// ExcludeRepository unregisters a repository and persists its exclusion without
// changing its files. Removing an exclusion lets a later init discover it again.
func ExcludeRepository(start, reference string, remove bool) (string, error) {
	root, err := Find(start)
	if err != nil {
		return "", err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return "", err
	}
	// Registered names use the same ambiguity checks as tag/update selection.
	if !remove {
		for _, repo := range config.Repositories {
			if repo.Name == reference || path.Clean(repo.Path) == path.Clean(reference) {
				i, err := resolveRepository(config, reference)
				if err != nil {
					return "", err
				}
				reference = config.Repositories[i].Path
				break
			}
		}
	}
	excluded, err := exclusionPath(reference)
	if err != nil {
		return "", err
	}
	if remove {
		config.ExcludedRepositories = slices.DeleteFunc(config.ExcludedRepositories, func(value string) bool {
			return path.Clean(value) == excluded
		})
	} else {
		addExclusion(&config, excluded)
	}
	if err := saveWorkspace(root, config); err != nil {
		return "", err
	}
	return excluded, nil
}
