package workspace

import (
	"fmt"
	"slices"
	"strings"
)

// RemoveRepositories forgets registrations without touching working trees or
// adding exclusions. Multiple collisions can be resolved in a single transaction.
func RemoveRepositories(start string, references []string, localOnly bool) ([]Repository, error) {
	load := LoadConfig
	if localOnly {
		load = readCatalog
	}
	ws, err := openCatalog(start, load)
	if err != nil {
		return nil, err
	}
	defer ws.close()
	catalog := ws.Config
	if localOnly {
		catalog.Repositories = filterLocal(catalog.Repositories, true)
	}
	var removed []Repository
	paths := make(map[string]bool)
	for _, reference := range references {
		i, err := resolveRepository(catalog, reference)
		if err != nil {
			return nil, err
		}
		repo := catalog.Repositories[i]
		if !paths[repo.Path] {
			removed = append(removed, repo)
			paths[repo.Path] = true
		}
	}
	ws.Config.Repositories = slices.DeleteFunc(ws.Config.Repositories, func(repo Repository) bool {
		return paths[repo.Path] && (!localOnly || repo.Local)
	})
	return removed, saveWorkspace(ws.Root, ws.Config)
}

// EditRepository changes catalog metadata only, never a checkout's origin.
func EditRepository(start, reference string, description, remote *string) (Repository, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return Repository{}, err
	}
	defer ws.close()
	i, err := resolveRepository(ws.Config, reference)
	if err != nil {
		return Repository{}, err
	}
	repo := &ws.Config.Repositories[i]
	if description != nil {
		repo.Description = strings.TrimSpace(*description)
	}
	if remote != nil {
		url, err := sanitizeRemote(strings.TrimSpace(*remote))
		if err != nil {
			return Repository{}, err
		}
		if (repo.Local && repo.Type == "symlink") || !isPortableRemote(url) {
			return Repository{}, fmt.Errorf("use a shareable URL for a shared repository or a local clone")
		}
		repo.URL = url
	}
	return *repo, saveWorkspace(ws.Root, ws.Config)
}

func RemoveDocumentation(start, reference string) (string, error) {
	path, err := documentationPath(reference)
	if err != nil {
		return "", err
	}
	ws, err := openWorkspace(start)
	if err != nil {
		return "", err
	}
	defer ws.close()
	for i, doc := range ws.Config.Documentation {
		if doc.Path == path {
			ws.Config.Documentation = slices.Delete(ws.Config.Documentation, i, i+1)
			return path, saveWorkspace(ws.Root, ws.Config)
		}
	}
	return "", fmt.Errorf("document %q is not registered", path)
}
