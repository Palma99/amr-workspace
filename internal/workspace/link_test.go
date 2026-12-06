package workspace

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAddLink(t *testing.T) {
	parent := t.TempDir()
	root, err := Create(parent, "workspace")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(parent, "external project")
	gitCommand(t, "init", "-q", source)
	gitCommand(t, "-C", source, "remote", "add", "origin", "https://user:secret@example.com/team/project.git")
	writeTestFile(t, filepath.Join(source, "notes.txt"), "existing work")
	before := gitCommand(t, "-C", source, "status", "--porcelain")
	link, err := Add(context.Background(), filepath.Join(root, "docs"), "../../external project", AddOptions{Link: true, Description: "External service"})
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink: %v, %v", info, err)
	}
	canonicalSource, err := filepath.EvalSymlinks(source)
	if err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(link); err != nil || target != canonicalSource {
		t.Fatalf("link target = %q, %v", target, err)
	}
	linkedFile, err := os.Stat(filepath.Join(link, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	sourceFile, err := os.Stat(filepath.Join(source, "notes.txt"))
	if err != nil || !os.SameFile(linkedFile, sourceFile) {
		t.Fatalf("link is not using the original working copy: %v", err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 {
		t.Fatalf("config: %+v, %v", config, err)
	}
	repo := config.Repositories[0]
	if repo.Type != "symlink" || repo.Target != canonicalSource || repo.Path != "repositories/external project" || repo.URL != "https://example.com/team/project.git" || repo.Description != "External service" {
		t.Fatalf("unexpected registration: %+v", repo)
	}
	// Links are local to this machine: agents.local.md lists them, agents.md does not.
	index := readTestFile(t, filepath.Join(root, "agents.local.md"))
	if !strings.Contains(index, "[external project](repositories/external%20project/) — External service") || strings.Contains(readTestFile(t, filepath.Join(root, "agents.md")), "external") {
		t.Fatalf("missing index entry: %s", index)
	}
	if after := gitCommand(t, "-C", source, "status", "--porcelain"); after != before {
		t.Fatalf("source working tree changed: %q -> %q", before, after)
	}
	if _, err := Add(context.Background(), root, source, AddOptions{Link: true}); err == nil {
		t.Fatal("duplicate link must fail")
	}
	if _, err := Init(context.Background(), root, InitOptions{Recursive: true}); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || !reflect.DeepEqual(config.Repositories[0], repo) {
		t.Fatalf("init lost link metadata: %+v, %v", config, err)
	}
}

func TestAddLinkToWorktreeWithoutRemote(t *testing.T) {
	main := filepath.Join(t.TempDir(), "main")
	gitCommand(t, "init", "-q", main)
	gitCommand(t, "-C", main, "-c", "user.name=AMR Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null", "commit", "--no-gpg-sign", "--allow-empty", "-m", "initial")
	source := filepath.Join(t.TempDir(), "checkout")
	gitCommand(t, "-C", main, "worktree", "add", "--detach", source)
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), root, source, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].URL != "" || config.Repositories[0].Type != "symlink" {
		t.Fatalf("worktree registration: %+v, %v", config, err)
	}
}

func TestAddLinkRejectsInvalidTargets(t *testing.T) {
	parent := t.TempDir()
	root, err := Create(parent, "workspace")
	if err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	bare := filepath.Join(parent, "bare.git")
	gitCommand(t, "init", "--bare", bare)
	// An ancestor repository would create a cycle back into the workspace.
	gitCommand(t, "init", "-q", parent)
	configBefore := readTestFile(t, filepath.Join(root, "config.toml"))
	indexBefore := readTestFile(t, filepath.Join(root, "agents.md"))
	for _, source := range []string{plain, bare, parent, filepath.Join(parent, "missing"), "https://example.com/repo.git"} {
		if _, err := Add(context.Background(), root, source, AddOptions{Link: true}); err == nil {
			t.Errorf("accepted invalid link target %q", source)
		}
	}
	if readTestFile(t, filepath.Join(root, "config.toml")) != configBefore || readTestFile(t, filepath.Join(root, "agents.md")) != indexBefore {
		t.Fatal("invalid link changed workspace metadata")
	}
	entries, err := os.ReadDir(filepath.Join(root, "repositories"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid link left files behind: %v, %v", entries, err)
	}
}

func TestAddLinkRollbackPreservesSource(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "service")
	gitCommand(t, "init", "-q", source)
	writeTestFile(t, filepath.Join(source, "keep.txt"), "keep this")
	writeTestFile(t, filepath.Join(root, "agents.md"), indexStart)
	before := readTestFile(t, filepath.Join(root, "config.toml"))
	if _, err := Add(context.Background(), root, source, AddOptions{Link: true}); err == nil {
		t.Fatal("expected metadata error")
	}
	if readTestFile(t, filepath.Join(source, "keep.txt")) != "keep this" {
		t.Fatal("source content changed during rollback")
	}
	if readTestFile(t, filepath.Join(root, "config.toml")) != before {
		t.Fatal("config changed during rollback")
	}
	if _, err := os.Lstat(filepath.Join(root, "repositories")); !os.IsNotExist(err) {
		t.Fatalf("failed link left a directory behind: %v", err)
	}
}
