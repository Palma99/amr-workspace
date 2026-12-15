package workspace

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestIdentityAndExplicitAdoption(t *testing.T) {
	ctx := t.Context()
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "child")
	gitCommand(t, "init", "-q", child)
	const unrelated = "version = 1\nname = 'child'\n"
	writeTestFile(t, filepath.Join(child, "config.toml"), unrelated)
	writeTestFile(t, filepath.Join(child, "AGENTS.md"), "initial")
	if found, err := Find(child); err != nil || found != root {
		t.Fatalf("nested config shadowed workspace: %s %v", found, err)
	}
	if err := Clean(ctx, child, CleanOptions{}, nil); err == nil {
		t.Fatal("clean accepted an unrelated project")
	}
	if _, err := Init(ctx, child, InitOptions{}); err == nil {
		t.Fatal("implicitly adopted unrelated config")
	}
	if readTestFile(t, filepath.Join(child, "config.toml")) != unrelated || readTestFile(t, filepath.Join(child, "AGENTS.md")) != "initial" {
		t.Fatal("unrelated files changed")
	}
	if _, err := Init(ctx, child, InitOptions{Adopt: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readTestFile(t, filepath.Join(child, "config.toml")), "amw = true") || strings.Contains(readTestFile(t, filepath.Join(child, "AGENTS.md")), "initial") {
		t.Fatal("adoption must mark workspace and regenerate index")
	}
	writeTestFile(t, filepath.Join(child, "AGENTS.md"), "manual content")
	if _, err := Init(ctx, child, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readTestFile(t, filepath.Join(child, "AGENTS.md")), "manual content") {
		t.Fatal("init must replace the entire index")
	}
}

func TestUnknownEntryFieldsRefuseWrites(t *testing.T) {
	for _, test := range []struct{ name, file, entry string }{
		{"shared", "config.toml", "[[repositories]]\nname='app'\npath='app'\nbranch='release'"},
		{"local", localConfigFile, "[[repositories]]\nname='app'\npath='app'\nowner='custom'"},
		{"document", "config.toml", "[[documentation]]\npath='docs/app.md'\ndescription='app'\nowner='custom'"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, err := Create(t.TempDir(), "team")
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(root, test.file)
			data := test.entry
			if test.file == "config.toml" {
				data = readTestFile(t, name) + "\n" + data
			}
			writeTestFile(t, name, data)
			if err := Sync(t.Context(), root, SyncOptions{}); err == nil || !strings.Contains(err.Error(), "unsupported field") {
				t.Fatalf("expected unsupported field, got %v", err)
			}
			if readTestFile(t, name) != data {
				t.Fatal("lost unknown fields")
			}
		})
	}
}

func TestSharedExclusionSuspendsLocalWithoutLosingIt(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "init", "-q", filepath.Join(root, "mine"))
	if _, err := Init(t.Context(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	local := readTestFile(t, filepath.Join(root, localConfigFile))
	shared := filepath.Join(root, "config.toml")
	writeTestFile(t, shared, readTestFile(t, shared)+"\nexcluded_repositories=['mine']\n")
	if err := Sync(t.Context(), root, SyncOptions{Report: func(SyncResult) error { t.Fatal("suspended repo synced"); return nil }}); err != nil {
		t.Fatal(err)
	}
	if readTestFile(t, filepath.Join(root, localConfigFile)) != local {
		t.Fatal("lost local registration")
	}
	if issues, err := Doctor(t.Context(), root); err != nil || len(issues) != 1 || !strings.Contains(issues[0], "suspended") {
		t.Fatalf("doctor %v %v", issues, err)
	}
	if _, err := ExcludeRepository(root, "mine", true); err != nil {
		t.Fatal(err)
	}
	entries, err := List(t.Context(), root, ListOptions{})
	if err != nil || len(entries) != 1 || entries[0].Name != "mine" {
		t.Fatalf("not restored: %+v %v", entries, err)
	}
}

func TestWorkspaceLockAndRelease(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := openWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := Sync(t.Context(), root, SyncOptions{}); err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("overlapping sync: %v", err)
	}
	if err := Clean(t.Context(), root, CleanOptions{}, nil); err == nil {
		t.Fatal("concurrent clean")
	}
	ws.close()
	if err := Sync(t.Context(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreeExcludesPreserveSiblingRules(t *testing.T) {
	teamGit(t)
	root, err := CreateWith(t.TempDir(), "main", CreateOptions{Git: true})
	if err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "-C", root, "add", ".")
	gitCommand(t, "-C", root, "commit", "-qm", "init")
	linked := filepath.Join(t.TempDir(), "checkout")
	gitCommand(t, "-C", root, "worktree", "add", "-q", linked)
	for _, dir := range []string{root, linked} {
		gitCommand(t, "init", "-q", filepath.Join(dir, filepath.Base(dir)+"-personal"))
		if _, err := Init(t.Context(), dir, InitOptions{}); err != nil {
			t.Fatal(err)
		}
		if status := gitCommand(t, "-C", dir, "status", "--porcelain"); status != "" {
			t.Fatalf("unignored: %s", status)
		}
	}
	if err := Clean(t.Context(), linked, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	rules := readTestFile(t, filepath.Join(root, ".git/info/exclude"))
	if !strings.Contains(rules, "/main-personal/") || strings.Contains(rules, "/checkout-personal/") {
		t.Fatal(rules)
	}
}

func TestSyncRejectsOccupiedPaths(t *testing.T) {
	root, err := Create(t.TempDir(), "test")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "empty")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "gone")
	if err := os.Symlink(missing, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Name: "test", Version: 1, Repositories: []Repository{{Name: "empty", Path: "empty"}, {Name: "broken", Path: "link", Type: "symlink", Target: missing, Local: true}}}
	if err := saveWorkspace(root, cfg); err != nil {
		t.Fatal(err)
	}
	for _, preview := range []bool{true, false} {
		var results []SyncStatus
		err := Sync(t.Context(), root, SyncOptions{Jobs: 2, DryRun: preview, Report: func(r SyncResult) error { results = append(results, r.Status); return nil }})
		if err == nil || !slices.Equal(results, []SyncStatus{SyncFailed, SyncFailed}) {
			t.Fatalf("results %v err %v", results, err)
		}
	}
	if target, err := os.Readlink(filepath.Join(root, "link")); err != nil || target != missing {
		t.Fatal("broken link replaced")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("occupied directory changed")
	}
}

func TestSyncPreviewAndParallelOrder(t *testing.T) {
	f := newUpdateFixture(t)
	service := f.clone(t, "service")
	f.advance(t)
	before := gitCommand(t, "-C", service, "rev-parse", "origin/main")
	f.config.Repositories = append(f.config.Repositories, Repository{Name: "api", Path: "apps/api", URL: f.remote}, Repository{Name: "web", Path: "apps/web", URL: f.remote})
	f.config.Integrations = []string{"claude"}
	f.save(t)
	for _, name := range []string{"AGENTS.md", "docs", ".agents"} {
		if err := os.Remove(filepath.Join(f.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	var results []string
	opts := SyncOptions{Jobs: 3, Update: true, DryRun: true, Report: func(r SyncResult) error {
		results = append(results, r.Repository.Name+":"+string(r.Status))
		return nil
	}}
	if err := Sync(t.Context(), f.root, opts); err != nil {
		t.Fatal(err)
	}
	if strings.Join(results, ",") != "service:planned,api:planned,web:planned" {
		t.Fatal(results)
	}
	if gitCommand(t, "-C", service, "rev-parse", "origin/main") != before {
		t.Fatal("preview fetched")
	}
	for _, name := range []string{"apps", "CLAUDE.md", "AGENTS.md", "docs", ".agents"} {
		if _, err := os.Stat(filepath.Join(f.root, name)); !os.IsNotExist(err) {
			t.Fatalf("preview created %s", name)
		}
	}
	results = nil
	opts.DryRun = false
	if err := Sync(t.Context(), f.root, opts); err != nil {
		t.Fatal(err)
	}
	if strings.Join(results, ",") != "service:updated,api:cloned,web:cloned" {
		t.Fatal(results)
	}
	if issues, err := Doctor(t.Context(), f.root); err != nil || len(issues) > 0 {
		t.Fatalf("%v %v", issues, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Sync(ctx, f.root, opts); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestResolveSharedLocalCollision(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "init", "-q", filepath.Join(root, "api"))
	if _, err := Init(t.Context(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(root, "config.toml")
	writeTestFile(t, shared, readTestFile(t, shared)+"\n[[repositories]]\nname='public'\npath='api'\ndescription=''\n")
	if err := Sync(t.Context(), root, SyncOptions{}); err == nil || !strings.Contains(err.Error(), "remove --local") {
		t.Fatalf("expected actionable error: %v", err)
	}
	if _, err := RemoveRepositories(root, []string{"api"}, true); err != nil {
		t.Fatal(err)
	}
	entries, err := List(t.Context(), root, ListOptions{Status: true})
	if err != nil || len(entries) != 1 || entries[0].Name != "public" || entries[0].State != "clean" {
		t.Fatalf("lost shared registration or files %v %v", entries, err)
	}
}

func TestRegisterPreservedLink(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "lib")
	gitCommand(t, "init", "-q", target)
	dest, err := Add(t.Context(), root, target, AddOptions{Link: true})
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRepositories(root, []string{"lib"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(t.Context(), root, target, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	if current, err := os.Lstat(dest); err != nil || !os.SameFile(old, current) {
		t.Fatal("existing link was replaced")
	}
}

func TestSyncAndUpdateValidateDeclaredLinkTarget(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	original := filepath.Join(parent, "api")
	replacement := filepath.Join(parent, "other")
	gitCommand(t, "init", "-q", original)
	gitCommand(t, "init", "-q", replacement)
	dest, err := Add(t.Context(), root, original, AddOptions{Link: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dest, dest+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(replacement, dest); err != nil {
		t.Fatal(err)
	}
	if err := Sync(t.Context(), root, SyncOptions{}); err == nil {
		t.Fatal("sync accepted a different checkout")
	}
	if err := Update(t.Context(), root, UpdateOptions{}, nil); err == nil {
		t.Fatal("update accepted a different checkout")
	}
}
