package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type SyncStatus string

const (
	SyncCloned    SyncStatus = "cloned"
	SyncLinked    SyncStatus = "linked"
	SyncPresent   SyncStatus = "present"
	SyncUpdated   SyncStatus = "updated"
	SyncUnchanged SyncStatus = "unchanged"
	SyncSkipped   SyncStatus = "skipped"
	SyncFailed    SyncStatus = "failed"
)

type SyncResult struct {
	Repository Repository
	Status     SyncStatus
	Message    string
}

type SyncOptions struct {
	// Tags limits the sync to repositories with at least one of these tags.
	Tags []string
	// Update pulls repositories that are already present, like update.
	Update bool
	// Report receives each repository result; ReportIntegration each agent file.
	Report            func(SyncResult) error
	ReportIntegration func(IntegrationResult) error
}

// Sync makes the working copy match the workspace configuration: it clones
// missing repositories, re-creates missing local links, refreshes the index,
// .gitignore and agent integration files, and optionally updates the rest.
// It never deletes or moves repositories, so it is safe to run repeatedly.
func Sync(ctx context.Context, start string, options SyncOptions) error {
	root, err := Find(start)
	if err != nil {
		return err
	}
	return syncRoot(ctx, root, options)
}

func syncRoot(ctx context.Context, root string, options SyncOptions) (err error) {
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	repos, err := config.selectedRepositories(options.Tags)
	if err != nil {
		return err
	}
	integrationChanges, err := planIntegrations(root, config.Integrations)
	if err != nil {
		return err
	}
	// Git does not keep empty directories, so a fresh clone may lack them.
	for _, name := range []string{".agents", "docs"} {
		if _, err := ensureDirectory(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	// Write .gitignore before cloning, so new repositories are never untracked files.
	if err := saveWorkspace(root, config); err != nil {
		return err
	}
	// Refresh availability after cloning, including partial failures or cancellation.
	defer func() {
		// Preserve both the operation and generation error.
		err = errors.Join(err, saveWorkspace(root, config))
	}()
	failures := 0
	seen := make(map[string]bool)
	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return err
		}
		result := syncRepository(ctx, root, repo, options.Update, seen)
		result.Repository = repo
		if result.Status == SyncFailed {
			failures++
		}
		if options.Report != nil {
			if err := options.Report(result); err != nil {
				return err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := applyIntegrations(integrationChanges, options.ReportIntegration); err != nil {
		return err
	}
	if failures > 0 {
		return fmt.Errorf("%d repositories could not be synchronized", failures)
	}
	return nil
}

func syncRepository(ctx context.Context, root string, repo Repository, update bool, seen map[string]bool) SyncResult {
	dir := filepath.Join(root, filepath.FromSlash(repo.Path))
	if _, err := os.Lstat(dir); err == nil {
		if !update {
			return SyncResult{Status: SyncPresent, Message: "already present"}
		}
		physical, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return SyncResult{Status: SyncFailed, Message: fmt.Sprintf("repository path unavailable: %v", err)}
		}
		if seen[physical] {
			return SyncResult{Status: SyncSkipped, Message: "same working tree already processed"}
		}
		seen[physical] = true
		result := updateRepository(ctx, physical)
		return SyncResult{Status: SyncStatus(result.Status), Message: result.Message}
	} else if !os.IsNotExist(err) {
		return SyncResult{Status: SyncFailed, Message: err.Error()}
	}
	if repo.Type == "symlink" {
		if _, err := os.Stat(repo.Target); err != nil {
			return SyncResult{Status: SyncFailed, Message: fmt.Sprintf("link target unavailable (%v): update target in %s", err, localConfigFile)}
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
			return SyncResult{Status: SyncFailed, Message: err.Error()}
		}
		if err := os.Symlink(repo.Target, dir); err != nil {
			return SyncResult{Status: SyncFailed, Message: fmt.Sprintf("create repository link: %v", err)}
		}
		return SyncResult{Status: SyncLinked, Message: "link re-created to " + repo.Target}
	}
	if repo.URL == "" {
		return SyncResult{Status: SyncSkipped, Message: "no remote URL to clone from: clone it manually or set url in the configuration"}
	}
	if err := cloneInto(ctx, repo.URL, dir); err != nil {
		return SyncResult{Status: SyncFailed, Message: err.Error()}
	}
	return SyncResult{Status: SyncCloned, Message: "cloned from " + repo.URL}
}

// cloneInto clones through a temporary sibling directory, so an interrupted
// clone never leaves a partial repository at the destination.
func cloneInto(ctx context.Context, source, destination string) error {
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".clone-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// Git's diagnostics can contain credentials: report only the exit status.
	if err := exec.CommandContext(ctx, "git", "clone", "-q", "--", source, filepath.Join(tmp, "repo")).Run(); err != nil {
		return fmt.Errorf("git clone failed; check the URL and your access: %w", err)
	}
	return os.Rename(filepath.Join(tmp, "repo"), destination)
}

// CloneOptions configures the initial synchronization and persistent local selection.
type CloneOptions struct {
	SyncOptions
	Exclude []string
	// Select returns repository references to exclude, before any child clone runs.
	Select func([]Repository) ([]string, error)
}

// Clone clones a workspace repository shared by a team into directory, or
// into a directory named after the URL, then synchronizes it.
func Clone(ctx context.Context, start, source, directory string, options CloneOptions) (string, error) {
	if strings.HasPrefix(source, "-") {
		return "", fmt.Errorf("invalid workspace URL %q", source)
	}
	if directory == "" {
		name, err := repositoryName(source)
		if err != nil {
			return "", err
		}
		directory = name
	}
	root := directory
	if !filepath.IsAbs(root) {
		root = filepath.Join(start, root)
	}
	if _, err := os.Lstat(root); err == nil {
		return "", fmt.Errorf("destination already exists: %s", root)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// Resolve local sources against the invocation directory.
	cloneSource := source
	if !strings.Contains(source, ":") && !filepath.IsAbs(source) {
		cloneSource = filepath.Join(start, source)
	}
	if err := cloneInto(ctx, cloneSource, root); err != nil {
		return "", err
	}
	config, err := LoadConfig(root)
	if err != nil {
		removeErr := os.RemoveAll(root)
		return "", errors.Join(fmt.Errorf("the cloned repository is not an amr-workspace workspace: %w", err), removeErr)
	}
	if options.Select != nil && len(options.Exclude) > 0 {
		return root, fmt.Errorf("cannot combine repository selection with explicit exclusions")
	}
	excluded := options.Exclude
	if options.Select != nil {
		excluded, err = options.Select(append([]Repository(nil), config.Repositories...))
		if err != nil {
			return root, err
		}
	}
	if err := ctx.Err(); err != nil {
		return root, err
	}
	if err := config.excludeLocally(excluded); err != nil {
		return root, err
	}
	// Validate filters before persisting the selection.
	if _, err := config.selectedRepositories(options.Tags); err != nil {
		return root, err
	}
	if err := saveWorkspace(root, config); err != nil {
		return root, err
	}
	return root, syncRoot(ctx, root, options.SyncOptions)
}
