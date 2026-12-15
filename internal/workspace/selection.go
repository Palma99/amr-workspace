package workspace

import (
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
	return (repo.Local && isExcluded(repo.Path, config.ExcludedRepositories)) || slices.Contains(config.LocalExcludedRepositories, path.Clean(repo.Path))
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

// ExcludeLocalRepository disables one exact path in this copy only, even before
// it is registered or exists. Init skips that directory; files are never removed.
func ExcludeLocalRepository(start, reference string, remove bool) (string, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return "", err
	}
	defer ws.close()
	root, config := ws.Root, ws.Config

	// Resolve registered names and paths first, preserving ambiguity errors.
	// Everything else is treated as a literal workspace-relative path.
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
	excluded, err := exclusionPath(reference)
	if err != nil {
		return "", err
	}
	if remove {
		config.LocalExcludedRepositories = slices.DeleteFunc(config.LocalExcludedRepositories, func(value string) bool { return value == excluded })
	} else {
		config.LocalExcludedRepositories = normalizeExclusions(append(config.LocalExcludedRepositories, excluded))
	}
	if err := saveWorkspace(root, config); err != nil {
		return "", err
	}
	return excluded, nil
}
