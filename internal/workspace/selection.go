package workspace

import (
	"fmt"
	"path"
	"slices"
)

func normalizeExclusions(paths []string) []string {
	result := make([]string, 0, len(paths))
	for _, value := range paths {
		result = append(result, path.Clean(value))
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func (config Config) locallyExcluded(repo Repository) bool {
	return slices.Contains(config.LocalExcludedRepositories, path.Clean(repo.Path))
}

// activeRepositories never changes the catalog used by shared configuration writers.
func (config Config) activeRepositories() []Repository {
	var result []Repository
	for _, repo := range config.Repositories {
		if !config.locallyExcluded(repo) {
			result = append(result, repo)
		}
	}
	return result
}

// selectedRepositories validates tags against the full catalog, then applies the
// local exclusions. An explicit tag never re-enables a locally disabled repository.
func (config Config) selectedRepositories(tags []string) ([]Repository, error) {
	repos, err := filterByTags(config.Repositories, tags)
	if err != nil {
		return nil, err
	}
	config.Repositories = repos
	return config.activeRepositories(), nil
}

func (config *Config) excludeLocally(references []string) error {
	var paths []string
	for _, reference := range references {
		i, err := resolveRepository(*config, reference)
		if err != nil {
			return err
		}
		paths = append(paths, config.Repositories[i].Path)
	}
	config.LocalExcludedRepositories = normalizeExclusions(append(config.LocalExcludedRepositories, paths...))
	return nil
}

// ExcludeLocalRepository disables one exact repository path in this copy only.
// Removing the exclusion allows the next sync to clone it. Files are never removed.
func ExcludeLocalRepository(start, reference string, remove bool) (string, error) {
	root, err := Find(start)
	if err != nil {
		return "", err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return "", err
	}
	var excluded string
	if i, resolveErr := resolveRepository(config, reference); resolveErr == nil {
		excluded = path.Clean(config.Repositories[i].Path)
	} else {
		// A stale exclusion can still be removed after the catalog changed.
		candidate, pathErr := exclusionPath(reference)
		if !remove || pathErr != nil || !slices.Contains(config.LocalExcludedRepositories, candidate) {
			return "", resolveErr
		}
		excluded = candidate
	}
	if remove {
		config.LocalExcludedRepositories = slices.DeleteFunc(config.LocalExcludedRepositories, func(value string) bool { return value == excluded })
	} else if err := config.excludeLocally([]string{excluded}); err != nil {
		return "", fmt.Errorf("local exclusion: %w", err)
	}
	if err := saveWorkspace(root, config); err != nil {
		return "", err
	}
	return excluded, nil
}
