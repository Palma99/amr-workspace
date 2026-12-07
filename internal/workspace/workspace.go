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
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// Create initializes a new workspace without overwriting existing paths.
func Create(parent, name string) (string, error) {
	return CreateWith(parent, name, CreateOptions{})
}

// CreateOptions configures CreateWith.
type CreateOptions struct {
	// Git initializes the workspace as a Git repository to share with a team.
	Git               bool
	Integrations      []string
	ReportIntegration func(IntegrationResult) error
}

// CreateWith creates a workspace like Create, optionally as a Git repository
// and with agent integrations.
func CreateWith(parent, name string, options CreateOptions) (root string, err error) {
	if !validName.MatchString(name) {
		return "", fmt.Errorf("invalid workspace name %q: use letters, digits, dots, underscores or hyphens, starting with a letter or digit", name)
	}
	root = filepath.Join(parent, name)
	if err = os.Mkdir(root, 0755); err != nil {
		return "", fmt.Errorf("create workspace: %w", err)
	}
	createdRoot := root
	defer func() {
		if err != nil {
			_ = os.RemoveAll(createdRoot)
		}
	}()
	if err = os.Mkdir(filepath.Join(root, "repositories"), 0755); err != nil {
		return root, err
	}
	if root, err = Init(context.Background(), root, InitOptions{Name: name, Integrations: options.Integrations, ReportIntegration: options.ReportIntegration}); err != nil {
		return root, err
	}
	if options.Git {
		if output, gitErr := exec.Command("git", "init", "-q", "--", root).CombinedOutput(); gitErr != nil {
			err = fmt.Errorf("git init failed: %w: %s", gitErr, strings.TrimSpace(string(output)))
		}
	}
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
		index, indexErr := os.Stat(filepath.Join(dir, "AGENTS.md"))
		if configErr == nil && !config.IsDir() && indexErr == nil && !index.IsDir() {
			if _, err := LoadConfig(dir); err != nil {
				return "", err
			}
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("workspace not found: run amr-workspace init or amr-workspace create first")
		}
		dir = parent
	}
}

func repositoryName(source string) (string, error) {
	path := strings.TrimRight(source, "/")
	if strings.Contains(source, "://") {
		u, err := url.Parse(source)
		if err != nil {
			return "", fmt.Errorf("invalid repository URL")
		}
		path = strings.TrimRight(u.Path, "/")
	}
	// Handle both URL paths and Git's user@host:path syntax.
	if i := strings.LastIndexAny(path, "/:"); i >= 0 {
		path = path[i+1:]
	}
	name := strings.TrimSuffix(path, ".git")
	if strings.HasPrefix(source, "-") || !validName.MatchString(name) {
		return "", fmt.Errorf("cannot determine a valid repository name")
	}
	return name, nil
}

type AddOptions struct {
	Description string
	Link        bool
	Tags        []string
	// Local registers the repository in config.local.toml only. Links and
	// repositories without a shareable remote URL are always local.
	Local bool
}

// Add clones or links a repository, then registers it in the workspace.
func Add(ctx context.Context, start, source string, options AddOptions) (string, error) {
	root, err := Find(start)
	if err != nil {
		return "", err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return "", err
	}
	tags := NormalizeTags(options.Tags)
	for _, tag := range tags {
		if err := ValidateTag(tag); err != nil {
			return "", err
		}
	}
	var target, remote string
	if options.Link {
		if strings.Contains(source, "://") {
			return "", fmt.Errorf("--link requires a local repository path")
		}
		target = source
		if !filepath.IsAbs(target) {
			target = filepath.Join(start, target)
		}
		target, err = filepath.Abs(target)
		if err != nil {
			return "", err
		}
		target, err = filepath.EvalSymlinks(target)
		if err != nil {
			return "", fmt.Errorf("resolve link target: %w", err)
		}
		physicalRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return "", err
		}
		if relativeRoot, err := filepath.Rel(target, physicalRoot); err == nil && filepath.IsLocal(relativeRoot) {
			return "", fmt.Errorf("link target must not contain the workspace itself")
		}
		repo, found, err := inspectRepository(ctx, filepath.Dir(target), target)
		if err != nil {
			return "", err
		}
		if !found {
			return "", fmt.Errorf("link target must be a Git repository or worktree root")
		}
		remote = repo.URL
	}
	name := filepath.Base(target)
	if !options.Link {
		name, err = repositoryName(source)
		if err != nil {
			return "", err
		}
	}
	relative := "repositories/" + name
	destination := filepath.Join(root, filepath.FromSlash(relative))
	for _, repo := range config.Repositories {
		if filepath.Clean(filepath.FromSlash(repo.Path)) == filepath.FromSlash(relative) {
			return "", fmt.Errorf("repository path %q is already registered", relative)
		}
	}
	if _, err := os.Lstat(destination); err == nil {
		return "", fmt.Errorf("repository %q already exists", name)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// Resolve local paths against the invocation directory, not Git's working directory.
	cloneSource := source
	if !strings.Contains(source, ":") && !filepath.IsAbs(source) {
		cloneSource = filepath.Join(start, source)
	}
	if !options.Link {
		remote, err = sanitizeRemote(cloneSource)
		if err != nil {
			return "", err
		}
	}
	repoDir := filepath.Join(root, "repositories")
	createdDir, err := ensureDirectory(repoDir)
	if err != nil {
		return "", err
	}
	if createdDir {
		defer os.Remove(repoDir) // Removes only if empty after a failed clone.
	}
	entry := Repository{Name: name, Path: relative, URL: remote, Description: options.Description, Tags: tags,
		Local: options.Local || options.Link || !isPortableRemote(remote)}
	if options.Link {
		if err := os.Symlink(target, destination); err != nil {
			return "", fmt.Errorf("create repository link: %w", err)
		}
		entry.Type, entry.Target = "symlink", target
	} else {
		tmp, err := os.MkdirTemp(repoDir, ".clone-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(tmp)
		cmd := exec.CommandContext(ctx, "git", "clone", "--", cloneSource, filepath.Join(tmp, "repo"))
		if _, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git clone failed for %q: %w", remote, err)
		}
		if err := os.Rename(filepath.Join(tmp, "repo"), destination); err != nil {
			return "", err
		}
	}
	config.Repositories = append(config.Repositories, entry)
	if err := saveWorkspace(root, config); err != nil {
		if options.Link {
			_ = os.Remove(destination)
		} else {
			_ = os.RemoveAll(destination)
		}
		return "", fmt.Errorf("register repository: %w", err)
	}
	return destination, nil
}
