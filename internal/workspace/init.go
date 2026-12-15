package workspace

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"amr-workspace/internal/bootstrap"
)

type InitOptions struct {
	Adopt        bool
	IncludeLinks bool
	// ReportSkippedLink receives a workspace-relative path and diagnostic.
	ReportSkippedLink func(string, string) error
	Name              string
	Recursive         bool
	Exclude           []string
	Describe          func(Repository) (string, error)
	// Integrations are enabled in addition to those already configured.
	Integrations []string
	// ReportIntegration receives the result for each enabled integration file.
	ReportIntegration func(IntegrationResult) error
}

// Init registers repositories in place and preserves existing workspace guidance.
func Init(ctx context.Context, directory string, options InitOptions) (string, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace path is not a directory: %s", root)
	}
	ws, err := lockWorkspace(root)
	if err != nil {
		return "", err
	}
	defer ws.close()
	config := Config{Version: configVersion, Name: filepath.Base(root)}
	if _, err := os.Lstat(filepath.Join(root, "config.toml")); err == nil {
		if !options.Adopt {
			if err := requireIdentity(root); err != nil {
				return "", err
			}
		}
		config, err = LoadConfig(root)
		if err != nil {
			return "", err
		}
	} else if !os.IsNotExist(err) {
		return "", err
	} else {
		if _, err := os.Lstat(filepath.Join(root, localConfigFile)); err == nil {
			return "", fmt.Errorf("found %s without config.toml: restore the shared configuration first", localConfigFile)
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	config.Managed = true
	if options.Name != "" {
		config.Name = options.Name
	}
	config.Integrations = normalizeIntegrations(append(config.Integrations, options.Integrations...))
	for _, reference := range options.Exclude {
		excluded, err := exclusionPath(reference)
		if err != nil {
			return "", err
		}
		addExclusion(&config, excluded)
	}
	if err := config.validate(); err != nil {
		return "", fmt.Errorf("%w (use --name to choose a valid workspace name)", err)
	}
	discovered, err := discover(ctx, root, config, options)
	if err != nil {
		return "", err
	}
	known := make(map[string]int)
	for i, repo := range config.Repositories {
		known[path.Clean(repo.Path)] = i
	}
	for _, repo := range discovered {
		if config.locallyExcluded(repo) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if i, ok := known[repo.Path]; ok {
			current := &config.Repositories[i]
			// Preserve catalog names, private registrations, tags and edited URLs.
			if current.URL == "" && (current.Local || isPortableRemote(repo.URL)) {
				current.URL = repo.URL
			}
			if repo.Type == "symlink" {
				current.Type, current.Target = repo.Type, repo.Target
			}
		} else {
			known[repo.Path] = len(config.Repositories)
			// Others cannot clone a repository without a shareable remote.
			repo.Local = !isPortableRemote(repo.URL)
			config.Repositories = append(config.Repositories, repo)
		}
		if options.Describe != nil {
			i := known[repo.Path]
			description, err := options.Describe(config.Repositories[i])
			if err != nil {
				return "", fmt.Errorf("describe repository %q: %w", config.Repositories[i].Name, err)
			}
			config.Repositories[i].Description = strings.TrimSpace(description)
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	integrationChanges, err := planIntegrations(root, config.Integrations)
	if err != nil {
		return "", err
	}
	write, err := prepareWorkspace(root, config)
	if err != nil {
		return "", err
	}
	readmePath := filepath.Join(root, "README.md")
	if _, err := os.Lstat(readmePath); os.IsNotExist(err) {
		data, err := bootstrap.RenderReadme(config.Name)
		if err != nil {
			return "", err
		}
		write.files = append(write.files, pendingFile{path: readmePath, old: fileState{mode: 0644}, data: data})
	} else if err != nil {
		return "", err
	}
	var created []string
	for _, name := range []string{".agents", "docs"} {
		dir := filepath.Join(root, name)
		added, err := ensureDirectory(dir)
		if err != nil {
			for _, dir := range created {
				_ = os.Remove(dir)
			}
			return "", err
		}
		if added {
			created = append(created, dir)
		}
	}
	if err := write.save(); err != nil {
		for _, dir := range created {
			_ = os.Remove(dir)
		}
		return "", err
	}
	if err := applyIntegrations(integrationChanges, options.ReportIntegration); err != nil {
		return "", fmt.Errorf("write integration files (run amw integrate to retry): %w", err)
	}
	return root, nil
}

func ensureDirectory(dir string) (bool, error) {
	if err := os.Mkdir(dir, 0755); err == nil {
		return true, nil
	} else if !os.IsExist(err) {
		return false, err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("expected a directory, without a symlink: %s", dir)
	}
	return false, nil
}

func discover(ctx context.Context, root string, config Config, options InitOptions) ([]Repository, error) {
	var links []string
	var result []Repository
	var visit func(string) error
	visit = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			isLink := options.IncludeLinks && entry.Type()&os.ModeSymlink != 0
			if (!entry.IsDir() && !isLink) || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules" || entry.Name() == "vendor" {
				continue
			}
			candidate := filepath.Join(dir, entry.Name())
			relative, err := filepath.Rel(root, candidate)
			if err != nil {
				return err
			}
			if isExcluded(filepath.ToSlash(relative), config.ExcludedRepositories) || slices.Contains(config.LocalExcludedRepositories, filepath.ToSlash(relative)) {
				continue
			}
			if isLink {
				links = append(links, filepath.ToSlash(relative))
				continue // A link is always a leaf, including in recursive scans.
			}
			repo, found, err := inspectRepository(ctx, root, candidate)
			if err != nil {
				return err
			}
			if found {
				result = append(result, repo)
				continue // Do not descend into repositories, including their submodules.
			}
			if options.Recursive || candidate == filepath.Join(root, "repositories") {
				if err := visit(candidate); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return result, nil
	}
	return discoverLinks(ctx, root, config, result, links, options.ReportSkippedLink)
}
