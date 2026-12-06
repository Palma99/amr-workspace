package workspace

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// TagChange describes the tags to add to and remove from one repository.
type TagChange struct {
	Add, Remove []string
}

// TagRepository updates the tags of the repository identified by name or path
// and refreshes the index. It returns the repository with its resulting tags.
func TagRepository(start, reference string, change TagChange) (Repository, error) {
	root, err := Find(start)
	if err != nil {
		return Repository{}, err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return Repository{}, err
	}
	i, err := resolveRepository(config, reference)
	if err != nil {
		return Repository{}, err
	}
	add, remove := NormalizeTags(change.Add), NormalizeTags(change.Remove)
	for _, tag := range append(slices.Clone(add), remove...) {
		if err := ValidateTag(tag); err != nil {
			return Repository{}, err
		}
	}
	repo := &config.Repositories[i]
	tags := slices.DeleteFunc(append(slices.Clone(repo.Tags), add...), func(tag string) bool {
		return slices.Contains(remove, tag)
	})
	repo.Tags = NormalizeTags(tags)
	if err := saveWorkspace(root, config); err != nil {
		return Repository{}, err
	}
	return *repo, nil
}

// TagGroup lists the repositories that share a tag.
type TagGroup struct {
	Tag          string
	Repositories []Repository
}

// ListTags groups the registered repositories by tag, in tag order. Untagged
// repositories are returned separately.
func ListTags(start string) (groups []TagGroup, untagged []Repository, err error) {
	root, err := Find(start)
	if err != nil {
		return nil, nil, err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return nil, nil, err
	}
	groups, untagged = groupByTag(config.Repositories)
	return groups, untagged, nil
}

func groupByTag(repos []Repository) ([]TagGroup, []Repository) {
	byTag := make(map[string][]Repository)
	var untagged []Repository
	for _, repo := range repos {
		if len(repo.Tags) == 0 {
			untagged = append(untagged, repo)
		}
		for _, tag := range repo.Tags {
			byTag[tag] = append(byTag[tag], repo)
		}
	}
	groups := make([]TagGroup, 0, len(byTag))
	for tag, members := range byTag {
		groups = append(groups, TagGroup{Tag: tag, Repositories: members})
	}
	slices.SortFunc(groups, func(a, b TagGroup) int { return strings.Compare(a.Tag, b.Tag) })
	return groups, untagged
}

// filterByTags keeps the repositories that have at least one of the tags. Every
// requested tag must match a repository, so that typos are reported.
func filterByTags(repos []Repository, tags []string) ([]Repository, error) {
	tags = NormalizeTags(tags)
	if len(tags) == 0 {
		return repos, nil
	}
	var result []Repository
	used := make(map[string]bool)
	for _, repo := range repos {
		matched := false
		for _, tag := range repo.Tags {
			if slices.Contains(tags, tag) {
				used[tag], matched = true, true
			}
		}
		if matched {
			result = append(result, repo)
		}
	}
	var unknown []string
	for _, tag := range tags {
		if !used[tag] {
			unknown = append(unknown, tag)
		}
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("no repositories tagged %s", strings.Join(unknown, ", "))
	}
	return result, nil
}

// resolveRepository finds a repository by workspace-relative path or by name.
func resolveRepository(config Config, reference string) (int, error) {
	clean := path.Clean(strings.TrimSuffix(strings.ReplaceAll(reference, "\\", "/"), "/"))
	for i, repo := range config.Repositories {
		if path.Clean(repo.Path) == clean {
			return i, nil
		}
	}
	var matches []int
	for i, repo := range config.Repositories {
		if repo.Name == reference {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return -1, fmt.Errorf("repository %q is not registered: use its name or workspace-relative path", reference)
	default:
		var paths []string
		for _, i := range matches {
			paths = append(paths, config.Repositories[i].Path)
		}
		return -1, fmt.Errorf("repository name %q is ambiguous: use one of the paths %s", reference, strings.Join(paths, ", "))
	}
}

// IsLocalRepository reports whether the repository cloned or linked at the
// absolute destination is registered only in config.local.toml.
func IsLocalRepository(start, destination string) (bool, error) {
	root, err := Find(start)
	if err != nil {
		return false, err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return false, err
	}
	for _, repo := range config.Repositories {
		if filepath.Join(root, filepath.FromSlash(repo.Path)) == destination {
			return repo.Local, nil
		}
	}
	return false, nil
}
