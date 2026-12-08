package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type updateFixture struct {
	root, seed, remote string
	config             Config
}

func commitUpdateFile(t *testing.T, dir, name, content string) {
	t.Helper()
	writeTestFile(t, filepath.Join(dir, name), content)
	gitCommand(t, "-C", dir, "add", "--", name)
	gitCommand(t, "-C", dir, "-c", "user.name=AMR Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null", "commit", "--no-gpg-sign", "-m", "update "+name)
}

func newUpdateFixture(t *testing.T) *updateFixture {
	t.Helper()
	// Merge fixture setup needs an identity even with --no-commit.
	// Keep fixtures independent of the developer's or CI runner's Git configuration.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "AMR Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "AMR Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	parent := t.TempDir()
	f := &updateFixture{seed: filepath.Join(parent, "seed"), remote: filepath.Join(parent, "remote.git")}
	gitCommand(t, "init", "--bare", "--initial-branch=main", f.remote)
	gitCommand(t, "clone", f.remote, f.seed)
	commitUpdateFile(t, f.seed, "tracked.txt", "initial\n")
	gitCommand(t, "-C", f.seed, "push", "-u", "origin", "main")
	var err error
	f.root, err = Create(parent, "workspace")
	if err != nil {
		t.Fatal(err)
	}
	f.config = Config{Version: configVersion, Name: "workspace"}
	return f
}

func (f *updateFixture) clone(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(f.root, name)
	gitCommand(t, "clone", f.remote, dir)
	f.config.Repositories = append(f.config.Repositories, Repository{Name: name, Path: name})
	return dir
}

func (f *updateFixture) save(t *testing.T) {
	t.Helper()
	if err := saveWorkspace(f.root, f.config); err != nil {
		t.Fatal(err)
	}
}

func (f *updateFixture) advance(t *testing.T) string {
	t.Helper()
	commitUpdateFile(t, f.seed, "tracked.txt", "remote update\n")
	gitCommand(t, "-C", f.seed, "push", "origin", "main")
	return gitCommand(t, "-C", f.seed, "rev-parse", "HEAD")
}

func collectUpdates(ctx context.Context, root string) ([]UpdateResult, error) {
	var results []UpdateResult
	err := Update(ctx, root, UpdateOptions{}, func(result UpdateResult) error {
		results = append(results, result)
		return nil
	})
	return results, err
}

func TestUpdateFastForwardAndUnchanged(t *testing.T) {
	f := newUpdateFixture(t)
	dir := f.clone(t, "service")
	f.save(t)
	// User defaults must not turn a pull into rebase, squash or a merge commit.
	for key, value := range map[string]string{"pull.rebase": "true", "pull.ff": "false", "pull.squash": "true", "merge.autostash": "true", "rebase.autostash": "true"} {
		gitCommand(t, "-C", dir, "config", key, value)
	}
	latest := f.advance(t)
	results, err := collectUpdates(context.Background(), filepath.Join(f.root, "docs"))
	if err != nil || len(results) != 1 || results[0].Status != UpdateUpdated {
		t.Fatalf("results: %+v, %v", results, err)
	}
	if head := gitCommand(t, "-C", dir, "rev-parse", "HEAD"); head != latest {
		t.Fatalf("HEAD = %s, want %s", head, latest)
	}
	if status := gitCommand(t, "-C", dir, "status", "--porcelain"); status != "" {
		t.Fatalf("updated repository is dirty: %s", status)
	}
	results, err = collectUpdates(context.Background(), f.root)
	if err != nil || len(results) != 1 || results[0].Status != UpdateUnchanged {
		t.Fatalf("repeat results: %+v, %v", results, err)
	}
}

func TestUpdateSkipsWorkInProgressAndContinuesAfterFailures(t *testing.T) {
	f := newUpdateFixture(t)
	want := make(map[string]UpdateStatus)
	heads, remoteHeads, statuses, dirs := make(map[string]string), make(map[string]string), make(map[string]string), make(map[string]string)
	for _, name := range []string{"unstaged", "staged", "untracked", "detached", "no-upstream", "merging", "diverged", "clean"} {
		dir := f.clone(t, name)
		dirs[name] = dir
		want[name] = UpdateSkipped
		switch name {
		case "unstaged":
			writeTestFile(t, filepath.Join(dir, "tracked.txt"), "local edits\n")
		case "staged":
			writeTestFile(t, filepath.Join(dir, "tracked.txt"), "staged edits\n")
			gitCommand(t, "-C", dir, "add", "tracked.txt")
		case "untracked":
			writeTestFile(t, filepath.Join(dir, "new.txt"), "untracked work\n")
			gitCommand(t, "-C", dir, "config", "status.showUntrackedFiles", "no")
		case "detached":
			gitCommand(t, "-C", dir, "checkout", "--detach")
		case "no-upstream":
			gitCommand(t, "-C", dir, "branch", "--unset-upstream")
		case "merging":
			gitCommand(t, "-C", dir, "checkout", "-b", "side")
			gitCommand(t, "-C", dir, "-c", "user.name=AMR Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null", "commit", "--no-gpg-sign", "--allow-empty", "-m", "side")
			gitCommand(t, "-C", dir, "checkout", "main")
			gitCommand(t, "-C", dir, "merge", "--no-ff", "--no-commit", "side")
		case "diverged":
			commitUpdateFile(t, dir, "local.txt", "local commit\n")
			want[name] = UpdateFailed
		case "clean":
			want[name] = UpdateUpdated
		}
		heads[name] = gitCommand(t, "-C", dir, "rev-parse", "HEAD")
		remoteHeads[name] = gitCommand(t, "-C", dir, "rev-parse", "origin/main")
		statuses[name] = gitCommand(t, "-C", dir, "status", "--porcelain=v1", "--untracked-files=all")
	}
	// Put a missing path before the others to verify that it cannot stop the batch.
	f.config.Repositories = append([]Repository{{Name: "missing", Path: "missing"}}, f.config.Repositories...)
	want["missing"] = UpdateFailed
	f.save(t)
	latest := f.advance(t)
	results, err := collectUpdates(context.Background(), f.root)
	if err == nil || len(results) != len(want) {
		t.Fatalf("results: %+v, %v", results, err)
	}
	for _, result := range results {
		name := result.Repository.Name
		if result.Status != want[name] {
			t.Errorf("%s: %+v, want %s", name, result, want[name])
		}
		if name == "missing" {
			continue
		}
		dir := dirs[name]
		wantHead := heads[name]
		if name == "clean" {
			wantHead = latest
		}
		if head := gitCommand(t, "-C", dir, "rev-parse", "HEAD"); head != wantHead {
			t.Errorf("%s: unexpected HEAD change", name)
		}
		if status := gitCommand(t, "-C", dir, "status", "--porcelain=v1", "--untracked-files=all"); status != statuses[name] {
			t.Errorf("%s: working tree or index changed", name)
		}
		if result.Status == UpdateSkipped {
			if remoteHead := gitCommand(t, "-C", dir, "rev-parse", "origin/main"); remoteHead != remoteHeads[name] {
				t.Errorf("%s: skipped repository fetched remote commits", name)
			}
		}
	}
}

func TestUpdateLinkedWorktreeAndDuplicate(t *testing.T) {
	f := newUpdateFixture(t)
	main := filepath.Join(t.TempDir(), "main")
	gitCommand(t, "clone", f.remote, main)
	source := filepath.Join(t.TempDir(), "checkout")
	gitCommand(t, "-C", main, "worktree", "add", "-b", "linked", "--track", source, "origin/main")
	if _, err := Add(context.Background(), f.root, source, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(f.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(f.root, "alias")); err != nil {
		t.Fatal(err)
	}
	config.Repositories = append(config.Repositories, Repository{Name: "alias", Path: "alias"})
	if err := saveWorkspace(f.root, config); err != nil {
		t.Fatal(err)
	}
	latest := f.advance(t)
	results, err := collectUpdates(context.Background(), f.root)
	if err != nil || len(results) != 2 || results[0].Status != UpdateUpdated || results[1].Status != UpdateSkipped {
		t.Fatalf("linked results: %+v, %v", results, err)
	}
	if head := gitCommand(t, "-C", source, "rev-parse", "HEAD"); head != latest {
		t.Fatal("original worktree was not updated")
	}
	if head := gitCommand(t, "-C", main, "rev-parse", "HEAD"); head == latest {
		t.Fatal("unregistered sibling worktree was updated")
	}
}

func TestUpdateSkippedDirtySubmodule(t *testing.T) {
	f := newUpdateFixture(t)
	dir := f.clone(t, "service")
	f.save(t)
	dependency := filepath.Join(t.TempDir(), "dependency")
	gitCommand(t, "clone", f.remote, dependency)
	gitCommand(t, "-C", dir, "-c", "protocol.file.allow=always", "submodule", "add", dependency, "dep")
	commitUpdateFile(t, dir, "local.txt", "register submodule\n")
	gitCommand(t, "-C", dir, "config", "submodule.dep.ignore", "all")
	gitCommand(t, "-C", dir, "config", "diff.ignoreSubmodules", "all")
	writeTestFile(t, filepath.Join(dir, "dep", "tracked.txt"), "local submodule edits\n")
	before := gitCommand(t, "-C", dir, "rev-parse", "origin/main")
	f.advance(t)
	results, err := collectUpdates(context.Background(), f.root)
	if err != nil || len(results) != 1 || results[0].Status != UpdateSkipped {
		t.Fatalf("dirty submodule results: %+v, %v", results, err)
	}
	if remoteHead := gitCommand(t, "-C", dir, "rev-parse", "origin/main"); remoteHead != before {
		t.Fatal("dirty submodule allowed a pull")
	}
}

func TestUpdateEmptyAndCanceled(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	results, err := collectUpdates(context.Background(), root)
	if err != nil || len(results) != 0 {
		t.Fatalf("empty results: %+v, %v", results, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Add an entry to exercise cancellation before visiting a repository.
	if err := saveWorkspace(root, Config{Version: configVersion, Name: "workspace", Repositories: []Repository{{Name: "repo", Path: "repo"}}}); err != nil {
		t.Fatal(err)
	}
	if err := Update(ctx, root, UpdateOptions{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
}
