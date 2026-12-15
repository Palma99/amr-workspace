package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// A link cannot point back to a directory containing its own destination.
// Resolve the workspace root even when the destination does not exist yet.
func resolveTarget(root, relative, source string) (string, error) {
	target, err := filepath.EvalSymlinks(source)
	if err != nil {
		return "", fmt.Errorf("broken, cyclic or inaccessible link: %w", err)
	}
	physicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if pathContains(target, filepath.Join(physicalRoot, relative)) {
		return "", fmt.Errorf("link would point back to a containing directory")
	}
	return target, nil
}

func inspectLink(ctx context.Context, root, relative string) (Repository, bool, error) {
	candidate := filepath.Join(root, relative)
	target, err := resolveTarget(root, relative, candidate)
	if err != nil {
		return Repository{}, false, err
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return Repository{}, false, err
	}
	repo, found, err := inspectRepository(ctx, root, candidate)
	if err != nil || !found {
		return Repository{}, false, err
	}
	if err := checkWorkingTree(ctx, target); err != nil {
		return Repository{}, false, err
	}
	repo.Type, repo.Target = "symlink", target
	return repo, true, nil
}

// Prefer a real checkout and existing registrations over newly found aliases.
// ReadDir gives deterministic order for multiple new aliases of one checkout.
func discoverLinks(ctx context.Context, root string, config Config, repos []Repository, links []string, report func(string, string) error) ([]Repository, error) {
	used := make(map[string]string)
	known := make(map[string]Repository)
	for _, repo := range config.Repositories {
		known[path.Clean(repo.Path)] = repo
		if config.locallyExcluded(repo) {
			continue
		}
		if repo.Type == "symlink" {
			used[repo.Target] = repo.Path
		}
	}
	for _, repo := range repos {
		physical, err := filepath.EvalSymlinks(filepath.Join(root, repo.Path))
		if err != nil {
			return nil, err
		}
		used[physical] = repo.Path
	}
	for _, relative := range links {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		repo, found, err := inspectLink(ctx, root, relative)
		if err == nil && !found {
			continue
		}
		if err == nil {
			if other, ok := used[repo.Target]; ok && other != relative {
				err = fmt.Errorf("same working tree as %s", other)
			} else if current := known[relative]; current.Type == "symlink" && current.Target != repo.Target {
				err = fmt.Errorf("target differs from the registered checkout")
			} else {
				used[repo.Target] = relative
				repos = append(repos, repo)
				continue
			}
		}
		if report != nil {
			if err := report(relative, err.Error()); err != nil {
				return nil, err
			}
		}
	}
	return repos, ctx.Err()
}

// Bind associates an existing shared entry with an explicit local checkout.
// An existing link is adopted only if it already points at the requested root.
func Bind(ctx context.Context, start, reference, source string) (string, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return "", err
	}
	defer ws.close()
	i, err := resolveRepository(ws.Config, reference)
	if err != nil {
		return "", err
	}
	repo := &ws.Config.Repositories[i]
	if repo.Local {
		return "", fmt.Errorf("%q is a personal registration, only shared repositories can be bound", repo.Path)
	}
	if ws.Config.locallyExcluded(*repo) {
		return "", fmt.Errorf("%q is disabled, use amw exclude --local --remove first", repo.Path)
	}
	if source == "" {
		return "", fmt.Errorf("a local checkout path is required")
	}
	if !filepath.IsAbs(source) {
		source = filepath.Join(start, source)
	}
	source, err = filepath.Abs(source)
	if err != nil {
		return "", err
	}
	target, err := resolveTarget(ws.Root, repo.Path, source)
	if err != nil {
		return "", err
	}
	if err := checkWorkingTree(ctx, target); err != nil {
		return "", err
	}
	for j, other := range ws.Config.Repositories {
		if i == j {
			continue
		}
		physical, err := filepath.EvalSymlinks(filepath.Join(ws.Root, other.Path))
		if (err == nil && physical == target) || other.Target == target {
			return "", fmt.Errorf("same working tree as %s", other.Path)
		}
	}
	repo.Type, repo.Target = "symlink", target
	dest, present, err := repositoryLocation(ws.Root, *repo)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if present {
		return repo.Path, saveWorkspace(ws.Root, ws.Config)
	}
	// Roll back only entries created here, in reverse order. Never remove a checkout.
	var created []string
	rollback := func(cause error) error {
		for j := len(created) - 1; j >= 0; j-- {
			cause = errors.Join(cause, os.Remove(created[j]))
		}
		return cause
	}
	parent := ws.Root
	for _, part := range strings.Split(path.Dir(path.Clean(repo.Path)), "/") {
		if part == "." {
			continue
		}
		parent = filepath.Join(parent, part)
		added, err := ensureDirectory(parent)
		if err != nil {
			return "", rollback(err)
		}
		if added {
			created = append(created, parent)
		}
	}
	if err := os.Symlink(target, dest); err != nil {
		return "", rollback(err)
	}
	created = append(created, dest)
	if err := ctx.Err(); err != nil {
		return "", rollback(err)
	}
	if err := saveWorkspace(ws.Root, ws.Config); err != nil {
		return "", rollback(err)
	}
	return repo.Path, nil
}

// Unbind only forgets the target. An adopted link belongs to the user.
func Unbind(start, reference string) (string, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return "", err
	}
	defer ws.close()
	i, err := resolveRepository(ws.Config, reference)
	if err != nil {
		return "", err
	}
	repo := &ws.Config.Repositories[i]
	if repo.Local || repo.Type != "symlink" {
		return "", fmt.Errorf("no local binding for %q", repo.Path)
	}
	repo.Type, repo.Target = "", ""
	return repo.Path, saveWorkspace(ws.Root, ws.Config)
}
