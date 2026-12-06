package workspace

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"amr-workspace/internal/bootstrap"
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// Create initializes a new workspace without overwriting existing paths.
func Create(parent, name string) (root string, err error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("invalid workspace name %q: use letters, digits, dots, underscores or hyphens, starting with a letter or digit", name)
	}
	index, err := bootstrap.RenderAgents(name)
	if err != nil {
		return "", err
	}
	root = filepath.Join(parent, name)
	if err = os.Mkdir(root, 0755); err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(root)
		}
	}()
	for _, dir := range []string{"agents", "docs", "repositories"} {
		if err = os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			return root, err
		}
	}
	if err = writeConfig(root, name); err != nil {
		return root, err
	}
	err = os.WriteFile(filepath.Join(root, "agents.md"), index, 0644)
	return root, err
}

// Find locates the nearest workspace, including when invoked from a repository.
func Find(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		config, configErr := os.Stat(filepath.Join(dir, "config.toml"))
		repos, reposErr := os.Stat(filepath.Join(dir, "repositories"))
		index, indexErr := os.Stat(filepath.Join(dir, "agents.md"))
		if configErr == nil && !config.IsDir() && reposErr == nil && repos.IsDir() && indexErr == nil && !index.IsDir() {
			if _, err := LoadConfig(dir); err != nil {
				return "", err
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("workspace not found: run this command inside a workspace created with amr-workspace create")
		}
		dir = parent
	}
}

func repositoryName(source string) (string, error) {
	path := strings.TrimRight(source, "/")
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		if err != nil {
			return "", fmt.Errorf("invalid repository URL: %w", err)
		}
		path = strings.TrimRight(u.Path, "/")
	}
	// Handle both URL paths and Git's user@host:path syntax.
	if i := strings.LastIndexAny(path, "/:"); i >= 0 {
		path = path[i+1:]
	}
	name := strings.TrimSuffix(path, ".git")
	if strings.HasPrefix(source, "-") || !validName.MatchString(name) {
		return "", fmt.Errorf("cannot determine a valid repository name from %q", source)
	}
	return name, nil
}

// Add clones into a temporary directory, then publishes the clone and index entry.
func Add(ctx context.Context, start, source string) (string, error) {
	root, err := Find(start)
	if err != nil {
		return "", err
	}
	name, err := repositoryName(source)
	if err != nil {
		return "", err
	}
	destination := filepath.Join(root, "repositories", name)
	if _, err := os.Lstat(destination); err == nil {
		return "", fmt.Errorf("repository %q already exists", name)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	indexPath := filepath.Join(root, "agents.md")
	index, err := os.ReadFile(indexPath)
	if err != nil {
		return "", err
	}
	// Resolve local paths against the invocation directory, not Git's working directory.
	cloneSource := source
	if !strings.Contains(source, ":") && !filepath.IsAbs(source) {
		cloneSource = filepath.Join(start, source)
	}
	tmp, err := os.MkdirTemp(filepath.Join(root, "repositories"), ".clone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	cmd := exec.CommandContext(ctx, "git", "clone", "--", cloneSource, filepath.Join(tmp, "repo"))
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git clone failed: %w\n%s", err, strings.TrimSpace(string(output)))
	}
	if err := os.Rename(filepath.Join(tmp, "repo"), destination); err != nil {
		return "", err
	}
	// Preserve user-written guidance when extending the repository index.
	updated := strings.TrimRight(string(index), "\n") + fmt.Sprintf("\n\n- [%s](repositories/%s/)\n", name, name)
	if err := os.WriteFile(indexPath, []byte(updated), 0644); err != nil {
		_ = os.RemoveAll(destination)
		return "", fmt.Errorf("update repository index: %w", err)
	}
	return destination, nil
}
