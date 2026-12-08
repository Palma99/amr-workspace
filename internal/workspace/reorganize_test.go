package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func collectReorganization(ctx context.Context, root string, dryRun bool) ([]ReorganizeResult, error) {
	var results []ReorganizeResult
	err := Reorganize(ctx, root, ReorganizeOptions{DryRun: dryRun}, func(result ReorganizeResult) error {
		results = append(results, result)
		return nil
	})
	return results, err
}

func TestReorganizeDryRunMoveAndRepeat(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"backend", "apps/frontend", "repositories/library"} {
		gitCommand(t, "init", "-q", filepath.Join(root, path))
	}
	backend := filepath.Join(root, "backend")
	commitUpdateFile(t, backend, "tracked.txt", "committed\n")
	gitCommand(t, "-C", backend, "remote", "add", "origin", "git@example.com:team/backend.git")
	writeTestFile(t, filepath.Join(backend, "tracked.txt"), "staged\n")
	gitCommand(t, "-C", backend, "add", "tracked.txt")
	writeTestFile(t, filepath.Join(backend, "tracked.txt"), "unstaged\n")
	writeTestFile(t, filepath.Join(backend, "untracked.txt"), "unfinished work\n")
	beforeStatus := gitCommand(t, "-C", backend, "status", "--porcelain=v1", "--untracked-files=all")
	beforeIndex := gitCommand(t, "-C", backend, "diff", "--cached", "--binary")
	beforeHead := gitCommand(t, "-C", backend, "rev-parse", "HEAD")
	if _, err := Init(context.Background(), root, InitOptions{Recursive: true, Describe: func(repo Repository) (string, error) {
		return "Purpose of " + repo.Name, nil
	}}); err != nil {
		t.Fatal(err)
	}
	indexPath, configPath := filepath.Join(root, "AGENTS.md"), filepath.Join(root, "config.toml")
	writeTestFile(t, filepath.Join(root, customAgentsFile), "Custom footer.\n")
	originalIndex, originalConfig := readTestFile(t, indexPath), readTestFile(t, configPath)
	configStat, err := os.Stat(configPath)
	if err != nil {
		t.Fatal(err)
	}
	results, err := collectReorganization(context.Background(), root, true)
	if err != nil || len(results) != 3 {
		t.Fatalf("dry run: %+v, %v", results, err)
	}
	planned := 0
	for _, result := range results {
		if result.Status == ReorganizePlanned {
			planned++
		}
	}
	if planned != 2 || readTestFile(t, indexPath) != originalIndex || readTestFile(t, configPath) != originalConfig {
		t.Fatal("dry run changed metadata or did not plan both moves")
	}
	if after, err := os.Stat(configPath); err != nil || !after.ModTime().Equal(configStat.ModTime()) {
		t.Fatal("dry run rewrote config.toml")
	}
	if _, err := os.Stat(backend); err != nil {
		t.Fatal("dry run moved the repository")
	}
	results, err = collectReorganization(context.Background(), root, false)
	if err != nil || len(results) != 3 {
		t.Fatalf("reorganize: %+v, %v", results, err)
	}
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, repo := range config.Repositories {
		if repo.Path != "repositories/"+repo.Name || repo.Description != "Purpose of "+repo.Name {
			t.Errorf("unexpected entry: %+v", repo)
		}
		if repo.Name == "backend" && repo.URL != "git@example.com:team/backend.git" {
			t.Fatal("origin URL changed")
		}
	}
	backend = filepath.Join(root, "repositories", "backend")
	if gitCommand(t, "-C", backend, "status", "--porcelain=v1", "--untracked-files=all") != beforeStatus || gitCommand(t, "-C", backend, "diff", "--cached", "--binary") != beforeIndex || gitCommand(t, "-C", backend, "rev-parse", "HEAD") != beforeHead {
		t.Fatal("repository history, index or working tree changed")
	}
	if readTestFile(t, filepath.Join(backend, "untracked.txt")) != "unfinished work\n" {
		t.Fatal("untracked work was lost")
	}
	newIndex, newConfig := readTestFile(t, indexPath), readTestFile(t, configPath)
	if !strings.Contains(newIndex, "[backend](repositories/backend/)") || !strings.Contains(newIndex, "Custom footer.\n") {
		t.Fatalf("incorrect index: %s", newIndex)
	}
	for _, old := range []string{"backend", "apps/frontend"} {
		if _, err := os.Stat(filepath.Join(root, old)); !os.IsNotExist(err) {
			t.Errorf("old path still exists: %s", old)
		}
	}
	results, err = collectReorganization(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range results {
		if result.Status != ReorganizeUnchanged {
			t.Errorf("repeat: %+v", result)
		}
	}
	if readTestFile(t, indexPath) != newIndex || readTestFile(t, configPath) != newConfig {
		t.Fatal("repeat changed workspace metadata")
	}
}

func TestReorganizeConflictsPreventAllMoves(t *testing.T) {
	for _, scenario := range []string{"occupied", "same basename", "missing", "overlap", "invalid index", "current directory", "destination symlink"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			gitCommand(t, "init", "-q", filepath.Join(root, "ready"))
			if scenario == "same basename" {
				gitCommand(t, "init", "-q", filepath.Join(root, "apps", "ready"))
			}
			if scenario == "overlap" {
				gitCommand(t, "init", "-q", filepath.Join(root, "ready", "nested"))
			}
			if _, err := Init(context.Background(), root, InitOptions{Recursive: true}); err != nil {
				t.Fatal(err)
			}
			config, err := LoadConfig(root)
			if err != nil {
				t.Fatal(err)
			}
			start := root
			switch scenario {
			case "occupied":
				if err := os.Mkdir(filepath.Join(root, "repositories"), 0755); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, filepath.Join(root, "repositories", "ready"), "keep this file")
			case "missing":
				config.Repositories = append(config.Repositories, Repository{Name: "missing", Path: "missing"})
			case "overlap":
				config.Repositories = append(config.Repositories, Repository{Name: "nested", Path: "ready/nested"})
			case "current directory":
				start = filepath.Join(root, "ready")
			case "destination symlink":
				if err := os.Symlink(t.TempDir(), filepath.Join(root, "repositories")); err != nil {
					t.Fatal(err)
				}
			}
			if err := saveWorkspace(root, config); err != nil {
				t.Fatal(err)
			}
			if scenario == "invalid index" {
				if err := os.Mkdir(filepath.Join(root, customAgentsFile), 0755); err != nil {
					t.Fatal(err)
				}
			}
			beforeConfig, beforeIndex := readTestFile(t, filepath.Join(root, "config.toml")), readTestFile(t, filepath.Join(root, "AGENTS.md"))
			for _, dry := range []bool{true, false} {
				if _, err := collectReorganization(context.Background(), start, dry); err == nil {
					t.Fatalf("accepted conflict (dry run %v)", dry)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "ready", ".git")); err != nil {
				t.Fatal("conflict moved a repository")
			}
			if readTestFile(t, filepath.Join(root, "config.toml")) != beforeConfig || readTestFile(t, filepath.Join(root, "AGENTS.md")) != beforeIndex {
				t.Fatal("conflict changed metadata")
			}
		})
	}
}

func TestReorganizeSkipsSpecialLayouts(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "main")
	gitCommand(t, "init", "-q", main)
	commitUpdateFile(t, main, "tracked.txt", "committed\n")
	checkout := filepath.Join(root, "checkout")
	gitCommand(t, "-C", main, "worktree", "add", "--detach", checkout)
	dependency := filepath.Join(t.TempDir(), "dependency")
	gitCommand(t, "init", "-q", dependency)
	commitUpdateFile(t, dependency, "tracked.txt", "dependency\n")
	superproject := filepath.Join(root, "superproject")
	gitCommand(t, "init", "-q", superproject)
	gitCommand(t, "-C", superproject, "-c", "protocol.file.allow=always", "submodule", "add", dependency, "dep")
	gitCommand(t, "init", "-q", filepath.Join(root, "ordinary"))
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), root, dependency, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	// Submodules are not discovered independently; register one explicitly too.
	config.Repositories = append(config.Repositories, Repository{Name: "dep", Path: "superproject/dep"})
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	results, err := collectReorganization(context.Background(), root, false)
	if err != nil || len(results) != 6 {
		t.Fatalf("results: %+v, %v", results, err)
	}
	for _, result := range results {
		want := ReorganizeSkipped
		if result.Repository.Name == "ordinary" {
			want = ReorganizeMoved
		}
		if result.Status != want {
			t.Errorf("%s: %+v, want %s", result.Repository.Name, result, want)
		}
	}
	gitCommand(t, "-C", checkout, "status", "--porcelain")
	gitCommand(t, "-C", filepath.Join(superproject, "dep"), "status", "--porcelain")
}

func TestReorganizePreservesKnownLinkTargets(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "project")
	gitCommand(t, "init", "-q", source)
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	config.Repositories = append(config.Repositories, Repository{Name: "alias", Path: "alias", Type: "symlink", Target: source})
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	results, err := collectReorganization(context.Background(), root, false)
	if err != nil || len(results) != 2 || results[0].Status != ReorganizeSkipped {
		t.Fatalf("results: %+v, %v", results, err)
	}
	if _, err := os.Stat(filepath.Join(root, "alias", ".git")); err != nil {
		t.Fatal("known symbolic link was broken")
	}
}

func TestReorganizeRollback(t *testing.T) {
	for _, scenario := range []string{"save failure", "late destination conflict"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			gitCommand(t, "init", "-q", filepath.Join(root, "one"))
			gitCommand(t, "init", "-q", filepath.Join(root, "two"))
			writeTestFile(t, filepath.Join(root, "one", "keep.txt"), "unfinished work")
			if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			root, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			config, err := LoadConfig(root)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := planReorganization(context.Background(), root, root, config)
			if err != nil || len(plan) != 2 {
				t.Fatalf("plan: %+v, %v", plan, err)
			}
			before := readTestFile(t, filepath.Join(root, "config.toml"))
			sentinel := errors.New("storage unavailable")
			commit := func() error {
				if _, err := os.Stat(filepath.Join(root, "repositories", "one", "keep.txt")); err != nil {
					t.Fatal("expected moves before saving metadata")
				}
				return sentinel
			}
			if scenario == "late destination conflict" {
				if err := os.Mkdir(filepath.Join(root, "repositories"), 0755); err != nil {
					t.Fatal(err)
				}
				writeTestFile(t, filepath.Join(root, "repositories", "two"), "do not overwrite")
				commit = func() error { t.Fatal("commit called after a move failure"); return nil }
			}
			if err := applyReorganization(context.Background(), root, plan, commit); err == nil {
				t.Fatal("expected failure")
			}
			if readTestFile(t, filepath.Join(root, "one", "keep.txt")) != "unfinished work" {
				t.Fatal("rollback lost user work")
			}
			for _, path := range []string{"one/.git", "two/.git"} {
				if _, err := os.Stat(filepath.Join(root, path)); err != nil {
					t.Fatalf("rollback did not restore %s: %v", path, err)
				}
			}
			if readTestFile(t, filepath.Join(root, "config.toml")) != before {
				t.Fatal("rollback changed config")
			}
			if scenario == "save failure" {
				if _, err := os.Stat(filepath.Join(root, "repositories")); !os.IsNotExist(err) {
					t.Fatal("rollback left a new destination directory")
				}
			} else if readTestFile(t, filepath.Join(root, "repositories", "two")) != "do not overwrite" {
				t.Fatal("late conflict was overwritten")
			}
		})
	}
}

func TestReorganizeEmptyDryRunAndCancellation(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		results, err := collectReorganization(context.Background(), root, dry)
		if err != nil || len(results) != 0 {
			t.Fatalf("empty: %+v, %v", results, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "repositories")); !os.IsNotExist(err) {
		t.Fatal("empty reorganize created a directory")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Reorganize(ctx, root, ReorganizeOptions{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
