package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

type SyncStatus string

const (
	SyncPlanned   SyncStatus = "planned"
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
	Update     bool
	DryRun     bool
	Jobs       int
	ReportFile func(string) error
	// Report receives each repository result; ReportIntegration each agent file.
	Report            func(SyncResult) error
	ReportIntegration func(IntegrationResult) error
}

// Sync makes the working copy match the workspace configuration: it clones
// missing repositories, re-creates missing local links, refreshes the index,
// .gitignore and agent integration files, and optionally updates the rest.
// It never deletes or moves repositories, so it is safe to run repeatedly.
func Sync(ctx context.Context, start string, options SyncOptions) error {
	ws, err := openWorkspace(start)
	if err != nil {
		return err
	}
	defer ws.close()
	return syncRoot(ctx, ws.Root, ws.Config, options)
}

func syncRoot(ctx context.Context, root string, config Config, options SyncOptions) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if options.Jobs < 0 {
		return fmt.Errorf("jobs must be positive")
	}
	repos, err := config.selectedRepositories(options.Tags)
	if err != nil {
		return err
	}
	integrationChanges, err := planIntegrations(root, config.Integrations)
	if err != nil {
		return err
	}
	write, err := prepareWorkspace(root, config)
	if err != nil {
		return err
	}
	for _, name := range []string{".agents", "docs"} {
		dir := filepath.Join(root, name)
		if options.DryRun {
			info, statErr := os.Lstat(dir)
			if os.IsNotExist(statErr) {
				if options.ReportFile != nil {
					if err := options.ReportFile(name + "/"); err != nil {
						return err
					}
				}
			} else if statErr != nil {
				return statErr
			} else if !info.IsDir() {
				return fmt.Errorf("expected a directory without a symlink: %s", dir)
			}
		} else if _, err := ensureDirectory(dir); err != nil {
			return err
		}
	}
	if options.DryRun {
		for _, file := range write.files {
			if file.changes() && options.ReportFile != nil {
				name, err := filepath.Rel(root, file.path)
				if err != nil {
					return err
				}
				if err := options.ReportFile(name); err != nil {
					return err
				}
			}
		}
		for i := range integrationChanges {
			integrationChanges[i].apply = nil
		}
	} else {
		// Ignore destinations before cloning and refresh availability even on failure.
		if err := write.save(); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, refreshIndex(root)) }()
	}
	failures, err := syncRepositories(ctx, root, repos, options)
	if err != nil {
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

// Reserve physical working trees in catalog order. Workers do not share
// mutable state or call reporters. Nested paths must be processed serially.
func syncRepositories(ctx context.Context, root string, repos []Repository, options SyncOptions) (int, error) {
	jobs := max(1, min(options.Jobs, len(repos)))
	if jobs > 1 {
		paths := make(map[string]bool)
		for _, repo := range repos {
			paths[filepath.Clean(repo.Path)] = true
		}
		for path := range paths {
			for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
				if paths[parent] {
					jobs = 1
					break
				}
			}
		}
	}
	failures := 0
	seen := make(map[string]bool)
	for i := 0; i < len(repos); i += jobs {
		if err := ctx.Err(); err != nil {
			return failures, err
		}
		batch := repos[i:min(i+jobs, len(repos))]
		results := make([]SyncResult, len(batch))
		var workers sync.WaitGroup
		for j, repo := range batch {
			dir, present, err := repositoryLocation(root, repo)
			if err != nil {
				results[j] = SyncResult{Status: SyncFailed, Message: err.Error()}
				continue
			}
			if options.Update && present {
				if seen[dir] {
					results[j] = SyncResult{Status: SyncSkipped, Message: "same working tree already processed"}
					continue
				}
				seen[dir] = true
			}
			workers.Go(func() { results[j] = syncRepository(ctx, dir, present, repo, options) })
		}
		workers.Wait()
		for j, result := range results {
			result.Repository = batch[j]
			if result.Status == SyncFailed {
				failures++
			}
			if options.Report != nil {
				if err := options.Report(result); err != nil {
					return failures, err
				}
			}
		}
	}
	return failures, ctx.Err()
}

// A missing entry can be restored. An occupied but invalid path must never be replaced.
func repositoryLocation(root string, repo Repository) (string, bool, error) {
	dir := filepath.Join(root, repo.Path)
	var expected string
	if repo.Type == "symlink" {
		target, err := resolveTarget(root, repo.Path, repo.Target)
		if err != nil {
			return "", false, fmt.Errorf("link target unavailable: %w", err)
		}
		expected = target
	}
	parent := root
	for _, part := range strings.Split(filepath.Dir(filepath.Clean(repo.Path)), string(filepath.Separator)) {
		if part == "." {
			continue
		}
		parent = filepath.Join(parent, part)
		info, err := os.Lstat(parent)
		if os.IsNotExist(err) {
			return dir, false, nil
		}
		if err != nil {
			return "", false, err
		}
		if !info.IsDir() {
			return "", false, fmt.Errorf("repository parent is not a directory or is a link: %s", parent)
		}
	}
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return dir, false, nil
	}
	if err != nil {
		return "", false, err
	}
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", true, fmt.Errorf("repository path unavailable: %w", err)
	}
	if repo.Type == "symlink" {
		if info.Mode()&os.ModeSymlink == 0 || expected != physical {
			return "", true, fmt.Errorf("expected link to %s", repo.Target)
		}
	}
	// Older catalogs can also point to a working tree through an alias
	// without a declared target. Validate its Git root before use.
	return physical, true, nil
}

func syncRepository(ctx context.Context, dir string, present bool, repo Repository, options SyncOptions) SyncResult {
	if err := ctx.Err(); err != nil {
		return SyncResult{Status: SyncFailed, Message: err.Error()}
	}
	if present {
		if options.Update {
			result := updateRepository(ctx, dir, options.DryRun)
			return SyncResult{Status: SyncStatus(result.Status), Message: result.Message}
		}
		if err := checkWorkingTree(ctx, dir); err != nil {
			return SyncResult{Status: SyncFailed, Message: err.Error()}
		}
		return SyncResult{Status: SyncPresent, Message: "already present"}
	}
	if repo.Type == "symlink" {
		target, err := filepath.EvalSymlinks(repo.Target)
		if err == nil {
			err = checkWorkingTree(ctx, target)
		}
		if err != nil {
			return SyncResult{Status: SyncFailed, Message: fmt.Sprintf("link target unavailable: %v", err)}
		}
		if options.DryRun {
			return SyncResult{Status: SyncPlanned, Message: "would re-create link to " + repo.Target}
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
			return SyncResult{Status: SyncFailed, Message: err.Error()}
		}
		if err := os.Symlink(repo.Target, dir); err != nil {
			return SyncResult{Status: SyncFailed, Message: err.Error()}
		}
		return SyncResult{Status: SyncLinked, Message: "link re-created to " + repo.Target}
	}
	if repo.URL == "" {
		return SyncResult{Status: SyncSkipped, Message: "no remote URL: clone manually or use amw edit --url"}
	}
	if options.DryRun {
		return SyncResult{Status: SyncPlanned, Message: "would clone repository"}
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
	if options.DryRun || options.Jobs < 0 {
		return "", fmt.Errorf("invalid clone options: preview is available only for sync and jobs must be positive")
	}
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
	ws, err := lockWorkspace(root)
	if err != nil {
		return root, err
	}
	defer ws.close()
	var config Config
	if err = requireIdentity(root); err == nil {
		config, err = LoadConfig(root)
	}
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
	return root, syncRoot(ctx, root, config, options.SyncOptions)
}
