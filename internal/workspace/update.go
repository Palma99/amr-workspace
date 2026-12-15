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

type UpdateStatus string

const (
	UpdateUpdated   UpdateStatus = "updated"
	UpdateUnchanged UpdateStatus = "unchanged"
	UpdateSkipped   UpdateStatus = "skipped"
	UpdateFailed    UpdateStatus = "failed"
)

type UpdateResult struct {
	Repository Repository
	Status     UpdateStatus
	Message    string
}

// UpdateOptions selects the repositories to update.
type UpdateOptions struct {
	// Tags limits the update to repositories with at least one of these tags.
	Tags []string
}

// Update processes each registered working tree once and reports results as it goes.
// Skipped repositories are expected; failures are reported after processing the rest.
func Update(ctx context.Context, start string, options UpdateOptions, report func(UpdateResult) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ws, err := openWorkspace(start)
	if err != nil {
		return err
	}
	defer ws.close()
	root, config := ws.Root, ws.Config

	repos, err := config.selectedRepositories(options.Tags)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	failures := 0
	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return err
		}
		physical, present, err := repositoryLocation(root, repo)
		var result UpdateResult
		switch {
		case err != nil:
			result = updateFailure(err)
		case !present:
			result = updateFailure(fmt.Errorf("repository path unavailable: %s", repo.Path))
		case seen[physical]:
			result = UpdateResult{Status: UpdateSkipped, Message: "same working tree already processed"}
		default:
			seen[physical] = true
			result = updateRepository(ctx, physical, false)
		}
		result.Repository = repo
		if result.Status == UpdateFailed {
			failures++
		}
		if report != nil {
			if err := report(result); err != nil {
				return err
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if failures > 0 {
		return fmt.Errorf("%d repository updates failed", failures)
	}
	return nil
}

func checkWorkingTree(ctx context.Context, dir string) error {
	// Require a root: Git otherwise silently discovers an ancestor workspace.
	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return fmt.Errorf("not a Git working tree root: %w", err)
	}
	top, err := updateGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	top, err = filepath.EvalSymlinks(top)
	if err != nil || top != dir {
		return fmt.Errorf("registered path is not a Git working tree root")
	}
	return nil
}

func updateRepository(ctx context.Context, dir string, preview bool) UpdateResult {
	if err := checkWorkingTree(ctx, dir); err != nil {
		return updateFailure(err)
	}
	gitDir, err := updateGit(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return updateFailure(err)
	}
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_LOG", "index.lock"} {
		if _, err := os.Lstat(filepath.Join(gitDir, marker)); err == nil {
			return UpdateResult{Status: UpdateSkipped, Message: "Git operation in progress (" + marker + ")"}
		} else if !os.IsNotExist(err) {
			return updateFailure(err)
		}
	}
	status, err := updateGit(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return updateFailure(err)
	}
	if status != "" {
		return UpdateResult{Status: UpdateSkipped, Message: "local changes (staged, unstaged or untracked files)"}
	}
	if _, err := updateGit(ctx, dir, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return UpdateResult{Status: UpdateSkipped, Message: "detached HEAD"}
		}
		return updateFailure(err)
	}
	if _, err := updateGit(ctx, dir, "rev-parse", "--verify", "@{upstream}"); err != nil {
		if ctx.Err() != nil {
			return updateFailure(ctx.Err())
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return UpdateResult{Status: UpdateSkipped, Message: "no available upstream for the current branch"}
		}
		return updateFailure(err)
	}
	if preview {
		return UpdateResult{Status: UpdateStatus(SyncPlanned), Message: "would pull --ff-only"}
	}
	before, err := updateGit(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return updateFailure(err)
	}
	// Explicitly override rebase/autostash settings and leave submodule worktrees alone.
	if _, err := updateGit(ctx, dir, "pull", "--ff-only", "--no-rebase", "--no-squash", "--no-autostash", "--no-recurse-submodules"); err != nil {
		return updateFailure(fmt.Errorf("pull failed; check remote access and branch divergence: %w", err))
	}
	after, err := updateGit(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return updateFailure(err)
	}
	if before == after {
		return UpdateResult{Status: UpdateUnchanged, Message: "no new commits to apply"}
	}
	return UpdateResult{Status: UpdateUpdated, Message: "fast-forward completed"}
}

func updateGit(ctx context.Context, dir string, args ...string) (string, error) {
	commandArgs := append([]string{"--no-optional-locks", "-C", dir}, args...)
	output, err := exec.CommandContext(ctx, "git", commandArgs...).Output()
	if err != nil {
		// Git diagnostics can contain credentials from remote URLs. Report only the
		// operation and exit status; leave authentication to the user's Git setup.
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(output)), nil
}

func updateFailure(err error) UpdateResult {
	return UpdateResult{Status: UpdateFailed, Message: err.Error()}
}
