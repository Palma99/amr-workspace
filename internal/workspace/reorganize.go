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

type ReorganizeOptions struct {
	DryRun bool
}

type ReorganizeStatus string

const (
	ReorganizePlanned   ReorganizeStatus = "planned"
	ReorganizeMoved     ReorganizeStatus = "moved"
	ReorganizeUnchanged ReorganizeStatus = "unchanged"
	ReorganizeSkipped   ReorganizeStatus = "skipped"
	ReorganizeBlocked   ReorganizeStatus = "blocked"
)

type ReorganizeResult struct {
	Repository  Repository
	Destination string
	Status      ReorganizeStatus
	Message     string
}

// Reorganize moves registered standalone repositories into repositories/.
// All paths and metadata are checked before the first move. DryRun is read-only.
func Reorganize(ctx context.Context, start string, options ReorganizeOptions, report func(ReorganizeResult) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := Find(start)
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	start, err = filepath.Abs(start)
	if err != nil {
		return err
	}
	start, err = filepath.EvalSymlinks(start)
	if err != nil {
		return err
	}
	if err := checkReorganizeDestination(root); err != nil {
		return err
	}
	plan, err := planReorganization(ctx, root, start, config)
	if err != nil {
		return err
	}
	updated := config
	updated.Repositories = append([]Repository(nil), config.Repositories...)
	blocked, moves := 0, 0
	for i, entry := range plan {
		if entry.Status == ReorganizeBlocked {
			blocked++
		}
		if entry.Status == ReorganizePlanned {
			updated.Repositories[i].Path = entry.Destination
			moves++
		}
	}
	// Validate and render metadata before any directories are moved.
	_, err = prepareWorkspace(root, updated)
	if err != nil {
		return err
	}
	if options.DryRun || blocked > 0 || moves == 0 {
		if err := reportReorganization(plan, report); err != nil {
			return err
		}
		if blocked > 0 {
			return fmt.Errorf("reorganization blocked by %d entries; no repositories moved", blocked)
		}
		return nil
	}
	if err := applyReorganization(ctx, root, plan, func() error {
		refreshed, err := prepareWorkspace(root, updated)
		if err != nil {
			return err
		}
		return refreshed.save()
	}); err != nil {
		return err
	}
	for i := range plan {
		if plan[i].Status == ReorganizePlanned {
			plan[i].Status = ReorganizeMoved
			plan[i].Message = "directory moved; configuration and index updated"
		}
	}
	return reportReorganization(plan, report)
}

func reportReorganization(plan []ReorganizeResult, report func(ReorganizeResult) error) error {
	if report != nil {
		for _, result := range plan {
			if err := report(result); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkReorganizeDestination(root string) error {
	dir := filepath.Join(root, "repositories")
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("repositories/ must be a directory without a symlink")
	}
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
		return fmt.Errorf("repositories/ is itself a Git repository; no repositories moved")
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func planReorganization(ctx context.Context, root, start string, config Config) ([]ReorganizeResult, error) {
	plan := make([]ReorganizeResult, len(config.Repositories))
	for i, repo := range config.Repositories {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		repo.Path = filepath.ToSlash(filepath.Clean(filepath.FromSlash(repo.Path)))
		entry := ReorganizeResult{Repository: repo, Destination: repo.Path, Status: ReorganizeUnchanged, Message: "already inside repositories/"}
		source := filepath.Join(root, filepath.FromSlash(repo.Path))
		switch {
		case config.locallyExcluded(repo):
			entry.Status, entry.Message = ReorganizeSkipped, "excluded in this local copy"
		case repo.Type == "symlink":
			entry.Status, entry.Message = ReorganizeSkipped, "registered symbolic link kept in place"
		default:
			info, err := os.Lstat(source)
			if err != nil {
				entry.Status, entry.Message = ReorganizeBlocked, fmt.Sprintf("repository path unavailable: %v", err)
			} else if info.Mode()&os.ModeSymlink != 0 {
				entry.Status, entry.Message = ReorganizeSkipped, "symbolic link kept in place"
			} else if !info.IsDir() {
				entry.Status, entry.Message = ReorganizeBlocked, "repository path is not a directory"
			} else if repo.Path == "repositories" {
				entry.Status, entry.Message = ReorganizeBlocked, "cannot move the repositories/ directory into itself"
			} else if !strings.HasPrefix(repo.Path, "repositories/") {
				entry.Destination = "repositories/" + filepath.Base(source)
				entry.Status, entry.Message = inspectReorganization(ctx, root, start, source)
				if entry.Status == ReorganizePlanned {
					destination := filepath.Join(root, filepath.FromSlash(entry.Destination))
					if _, err := os.Lstat(destination); err == nil {
						entry.Status, entry.Message = ReorganizeBlocked, "destination already exists"
					} else if !os.IsNotExist(err) {
						entry.Status, entry.Message = ReorganizeBlocked, err.Error()
					}
				}
			}
		}
		plan[i] = entry
	}
	// A move must not relocate another registered entry or break a known link.
	for i := range plan {
		if plan[i].Status != ReorganizePlanned {
			continue
		}
		source := filepath.Join(root, filepath.FromSlash(plan[i].Repository.Path))
		for j, other := range plan {
			if i == j {
				continue
			}
			otherPath := filepath.Join(root, filepath.FromSlash(other.Repository.Path))
			if pathContains(source, otherPath) || pathContains(otherPath, source) {
				plan[i].Status, plan[i].Message = ReorganizeBlocked, "overlaps registered repository "+other.Repository.Path
				break
			}
			if other.Status == ReorganizePlanned && strings.EqualFold(plan[i].Destination, other.Destination) {
				// Check case-insensitively so the plan is safe on macOS and Windows too.
				plan[i].Status, plan[i].Message = ReorganizeBlocked, "destination also required by "+other.Repository.Path
				plan[j].Status, plan[j].Message = ReorganizeBlocked, "destination also required by "+plan[i].Repository.Path
				break
			}
			target := other.Repository.Target
			if resolved, err := filepath.EvalSymlinks(otherPath); err == nil && resolved != otherPath {
				target = resolved
			}
			if target != "" && pathContains(source, target) {
				plan[i].Status, plan[i].Message = ReorganizeSkipped, "referenced by registered symbolic link "+other.Repository.Path
				break
			}
		}
	}
	return plan, nil
}

func inspectReorganization(ctx context.Context, root, start, source string) (ReorganizeStatus, string) {
	physical, err := filepath.EvalSymlinks(source)
	if err != nil {
		return ReorganizeBlocked, err.Error()
	}
	if physical != source {
		return ReorganizeSkipped, "path traverses a symbolic link"
	}
	if pathContains(source, start) {
		return ReorganizeBlocked, "contains the current directory; run reorganize from the workspace root"
	}
	gitDir := filepath.Join(source, ".git")
	info, err := os.Lstat(gitDir)
	if err != nil {
		return ReorganizeBlocked, "not a Git working tree root"
	}
	if !info.IsDir() {
		return ReorganizeSkipped, "Git worktree, submodule or separate Git directory requires dedicated handling"
	}
	top, err := updateGit(ctx, source, "rev-parse", "--show-toplevel")
	if err != nil {
		return ReorganizeBlocked, err.Error()
	}
	if top, err = filepath.EvalSymlinks(top); err != nil || top != source {
		return ReorganizeBlocked, "not a standalone Git working tree root"
	}
	for dir := filepath.Dir(source); dir != root && pathContains(root, dir); dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return ReorganizeSkipped, "nested inside another Git repository"
		} else if !os.IsNotExist(err) {
			return ReorganizeBlocked, err.Error()
		}
	}
	parent, err := updateGit(ctx, source, "rev-parse", "--show-superproject-working-tree")
	if err != nil {
		return ReorganizeBlocked, err.Error()
	}
	if parent != "" {
		return ReorganizeSkipped, "repository is a submodule"
	}
	markers := []string{
		filepath.Join(source, ".gitmodules"),
		filepath.Join(gitDir, "worktrees"),
		filepath.Join(gitDir, "modules"),
		filepath.Join(gitDir, "commondir"),
		filepath.Join(gitDir, "objects", "info", "alternates"),
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_LOG", "index.lock"} {
		markers = append(markers, filepath.Join(gitDir, name))
	}
	for _, marker := range markers {
		if _, err := os.Lstat(marker); err == nil {
			return ReorganizeSkipped, "Git layout or operation requires dedicated handling (" + filepath.Base(marker) + ")"
		} else if !os.IsNotExist(err) {
			return ReorganizeBlocked, err.Error()
		}
	}
	if _, err := updateGit(ctx, source, "config", "--get", "core.worktree"); err == nil {
		return ReorganizeSkipped, "explicit core.worktree setting"
	} else {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return ReorganizeBlocked, err.Error()
		}
	}
	return ReorganizePlanned, "move directory without changing its contents"
}

func pathContains(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(relative)
}

func applyReorganization(ctx context.Context, root string, plan []ReorganizeResult, commit func() error) (err error) {
	created, err := ensureDirectory(filepath.Join(root, "repositories"))
	if err != nil {
		return err
	}
	var moved []ReorganizeResult
	defer func() {
		if err == nil {
			return
		}
		for i := len(moved) - 1; i >= 0; i-- {
			entry := moved[i]
			source, destination := filepath.Join(root, filepath.FromSlash(entry.Repository.Path)), filepath.Join(root, filepath.FromSlash(entry.Destination))
			if _, checkErr := os.Lstat(source); !os.IsNotExist(checkErr) {
				err = errors.Join(err, fmt.Errorf("rollback %s: original path is no longer available; repository remains at %s", entry.Repository.Path, entry.Destination))
				continue
			}
			if rollbackErr := os.Rename(destination, source); rollbackErr != nil {
				err = errors.Join(err, fmt.Errorf("rollback %s from %s: %w", entry.Repository.Path, entry.Destination, rollbackErr))
			}
		}
		if created {
			_ = os.Remove(filepath.Join(root, "repositories")) // Only removes an empty directory.
		}
	}()
	for _, entry := range plan {
		if entry.Status != ReorganizePlanned {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		source, destination := filepath.Join(root, filepath.FromSlash(entry.Repository.Path)), filepath.Join(root, filepath.FromSlash(entry.Destination))
		if _, err := os.Lstat(destination); !os.IsNotExist(err) {
			return fmt.Errorf("destination %s is no longer available", entry.Destination)
		}
		if err := os.Rename(source, destination); err != nil {
			return fmt.Errorf("move %s to %s: %w", entry.Repository.Path, entry.Destination, err)
		}
		moved = append(moved, entry)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return commit()
}
