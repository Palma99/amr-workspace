package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Entry deliberately omits remote URLs and absolute link targets.
type Entry struct {
	Name        string   `json:"name"`
	Path        string   `json:"path"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Local       bool     `json:"local"`
	Linked      bool     `json:"linked"`
	Excluded    bool     `json:"excluded"`
	State       string   `json:"state,omitempty"`
	Branch      string   `json:"branch,omitempty"`
	Detail      string   `json:"detail,omitempty"`
}

type ListOptions struct {
	Tags   []string
	All    bool
	Status bool
}

func List(ctx context.Context, start string, options ListOptions) ([]Entry, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return nil, err
	}
	defer ws.close()
	repos, err := filterByTags(ws.Config.Repositories, options.Tags)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(repos))
	for _, repo := range repos {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		excluded := ws.Config.locallyExcluded(repo)
		if excluded && !options.All {
			continue
		}
		entry := Entry{Name: repo.Name, Path: repo.Path, Description: repo.Description, Tags: append([]string{}, repo.Tags...), Local: repo.Local, Linked: repo.Type == "symlink", Excluded: excluded}
		if options.Status {
			if excluded {
				entry.State = "excluded"
			} else {
				entry.State, entry.Branch, entry.Detail = repositoryStatus(ctx, ws.Root, repo)
			}
		}
		entries = append(entries, entry)
	}
	return entries, ctx.Err()
}

func repositoryStatus(ctx context.Context, root string, repo Repository) (string, string, string) {
	dir, present, err := repositoryLocation(root, repo)
	if err != nil {
		return "invalid", "", err.Error()
	}
	if !present {
		return "missing", "", ""
	}
	if err := checkWorkingTree(ctx, dir); err != nil {
		return "invalid", "", err.Error()
	}
	output, err := updateGit(ctx, dir, "status", "--porcelain=v2", "--branch", "--untracked-files=normal", "--ignore-submodules=none")
	if err != nil {
		return "invalid", "", err.Error()
	}
	state, branch := "clean", ""
	for line := range strings.SplitSeq(output, "\n") {
		if name, ok := strings.CutPrefix(line, "# branch.head "); ok {
			branch = name
		}
		if line != "" && !strings.HasPrefix(line, "# ") {
			state = "dirty"
		}
	}
	return state, branch, ""
}

// Doctor is offline. Missing repositories are checked only for the active selection.
func Doctor(ctx context.Context, start string) ([]string, error) {
	ws, err := openWorkspace(start)
	if err != nil {
		return nil, err
	}
	defer ws.close()
	var issues []string
	for _, repo := range ws.Config.Repositories {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if repo.Local && isExcluded(repo.Path, ws.Config.ExcludedRepositories) {
			issues = append(issues, repo.Path+": local registration suspended by a shared exclusion")
			continue
		}
		if ws.Config.locallyExcluded(repo) {
			continue
		}
		dir, present, err := repositoryLocation(ws.Root, repo)
		if err != nil {
			issues = append(issues, repo.Path+": "+err.Error())
			continue
		}
		plan := syncRepository(ctx, dir, present, repo, SyncOptions{DryRun: true})
		switch plan.Status {
		case SyncFailed, SyncSkipped:
			issues = append(issues, repo.Path+": "+plan.Message)
		case SyncPlanned:
			issues = append(issues, repo.Path+": missing, run amw sync")
		}
	}
	for _, doc := range ws.Config.Documentation {
		if ok, err := inspectDocumentation(ws.Root, doc.Path); err == nil && !ok {
			issues = append(issues, doc.Path+": registered document missing")
		}
	}
	for _, name := range []string{"docs", ".agents"} {
		info, err := os.Lstat(filepath.Join(ws.Root, name))
		if err != nil || !info.IsDir() {
			issues = append(issues, name+": missing or invalid workspace directory")
		}
	}
	write, err := prepareWorkspace(ws.Root, ws.Config)
	if err != nil {
		issues = append(issues, err.Error())
	} else {
		for _, file := range write.files {
			if file.changes() {
				issues = append(issues, filepath.Base(file.path)+": stale or missing, run amw sync")
			}
		}
	}
	changes, err := planIntegrations(ws.Root, ws.Config.Integrations)
	if err != nil {
		issues = append(issues, err.Error())
	}
	for _, change := range changes {
		if change.apply != nil {
			issues = append(issues, fmt.Sprintf("%s: integration needs refresh, run amw sync", change.result.File))
		}
	}
	return issues, ctx.Err()
}
