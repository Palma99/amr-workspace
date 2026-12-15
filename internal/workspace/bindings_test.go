package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func makeTestLink(t *testing.T, dest, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dest); err != nil {
		t.Fatal(err)
	}
}

func TestTeamAdoptsDomainLinksInPlace(t *testing.T) {
	ctx := t.Context()
	remotes := teamGit(t)
	publish(t, remotes, "fsbo-api")
	base := t.TempDir()
	root := filepath.Join(base, "fsbo")
	gitCommand(t, "init", "-q", root)
	source := filepath.Join(base, "workspaces/fsbo-api")
	gitCommand(t, "clone", "-q", "git@example.com:team/fsbo-api.git", source)
	writeTestFile(t, filepath.Join(source, "work.txt"), "unfinished")
	alias := filepath.Join(root, "backend")
	const relative = "../workspaces/fsbo-api"
	makeTestLink(t, alias, relative)
	old, err := os.Lstat(alias)
	if err != nil {
		t.Fatal(err)
	}
	private := filepath.Join(base, "workspaces/scratch")
	gitCommand(t, "init", "-q", private)
	makeTestLink(t, filepath.Join(root, "my-local"), private)
	if _, err := Init(ctx, root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if entries, err := List(ctx, root, ListOptions{}); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if _, err := Init(ctx, root, InitOptions{IncludeLinks: true, Describe: func(r Repository) (string, error) { return "About " + r.Name, nil }}); err != nil {
		t.Fatal(err)
	}
	if _, err := TagRepository(root, "backend", TagChange{Add: []string{"api"}}); err != nil {
		t.Fatal(err)
	}
	shared := readTestFile(t, filepath.Join(root, "config.toml"))
	local := readTestFile(t, filepath.Join(root, localConfigFile))
	if !strings.Contains(shared, "git@example.com:team/fsbo-api.git") || !strings.Contains(shared, "About backend") || !strings.Contains(shared, "backend") {
		t.Fatal(shared)
	}
	for _, value := range []string{"my-local", "workspaces/", "symlink", "target", "bindings", "scratch"} {
		if strings.Contains(shared, value) {
			t.Fatalf("shared %q: %s", value, shared)
		}
	}
	if !strings.Contains(local, "[[bindings]]") || !strings.Contains(local, "workspaces/fsbo-api") || !strings.Contains(local, "my-local") || strings.Contains(local, "About backend") {
		t.Fatal(local)
	}
	for _, opts := range []InitOptions{{IncludeLinks: true}, {}} {
		if _, err := Init(ctx, root, opts); err != nil {
			t.Fatal(err)
		}
		if readTestFile(t, filepath.Join(root, "config.toml")) != shared || readTestFile(t, filepath.Join(root, localConfigFile)) != local {
			t.Fatal("init changed registrations")
		}
	}
	if info, err := os.Lstat(alias); err != nil || !os.SameFile(info, old) {
		t.Fatal("replaced existing link")
	}
	if got, err := os.Readlink(alias); err != nil || got != relative {
		t.Fatal("rewrote relative link")
	}
	entries, err := List(ctx, root, ListOptions{Status: true, Tags: []string{"api"}})
	if err != nil || len(entries) != 1 || entries[0].State != "dirty" || entries[0].Local || !entries[0].Linked {
		t.Fatal(entries, err)
	}
	if index := readTestFile(t, filepath.Join(root, "AGENTS.md")); !strings.Contains(index, "[backend](backend/)") || strings.Contains(index, "workspaces/") {
		t.Fatal(index)
	}
	gitCommand(t, "-C", root, "add", ".")
	if staged := gitCommand(t, "-C", root, "diff", "--cached", "--name-only"); staged != ".gitignore\nREADME.md\nconfig.toml" {
		t.Fatalf("unexpected staged files: %s", staged)
	}
	gitCommand(t, "-C", root, "commit", "-qm", "share domain")
	other, err := Clone(ctx, t.TempDir(), root, "teammate", CloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(other, "backend")); err != nil || !info.IsDir() {
		t.Fatal("teammate did not receive a normal clone")
	}
	if readTestFile(t, filepath.Join(other, "backend/README")) != "fsbo-api" {
		t.Fatal("wrong origin")
	}
	if _, err := os.Lstat(filepath.Join(other, "my-local")); !os.IsNotExist(err) {
		t.Fatal("personal link shared")
	}
	if status := gitCommand(t, "-C", other, "status", "--porcelain"); status != "" {
		t.Fatal(status)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if _, err := ExcludeLocalRepository(root, "backend", false); err != nil {
		t.Fatal(err)
	}
	if err := Sync(ctx, root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(alias); !os.IsNotExist(err) {
		t.Fatal("excluded link restored")
	}
	if _, err := ExcludeLocalRepository(root, "backend", true); err != nil {
		t.Fatal(err)
	}
	if err := Sync(ctx, root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(alias); err != nil {
		t.Fatal("sync did not restore link", err)
	}
	if readTestFile(t, filepath.Join(alias, "work.txt")) != "unfinished" {
		t.Fatal("work changed")
	}
	if status := gitCommand(t, "-C", root, "status", "--porcelain"); status != "" {
		t.Fatal(status)
	}
	if err := Clean(ctx, root, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if readTestFile(t, filepath.Join(alias, "work.txt")) != "unfinished" {
		t.Fatal("clean changed link or target")
	}
}

func TestIncludeLinksSkipsInvalidDuplicateAndExcluded(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "domain")
	gitCommand(t, "init", "-q", filepath.Join(root, "real"))
	source := filepath.Join(base, "outside/project")
	gitCommand(t, "init", "-q", source)
	gitCommand(t, "-C", source, "remote", "add", "origin", "https://u:secret@example.com/team/api.git?secret=token")
	makeTestLink(t, filepath.Join(root, "a-real"), "real")
	makeTestLink(t, filepath.Join(root, "apps/api"), source)
	makeTestLink(t, filepath.Join(root, "apps/duplicate"), source)
	makeTestLink(t, filepath.Join(root, "apps/ignored"), "missing")
	makeTestLink(t, filepath.Join(root, "broken"), "missing")
	makeTestLink(t, filepath.Join(root, "cycle"), "cycle")
	makeTestLink(t, filepath.Join(root, "parent"), base)
	makeTestLink(t, filepath.Join(root, "container"), filepath.Dir(source))
	makeTestLink(t, filepath.Join(root, ".hidden"), source)
	writeTestFile(t, filepath.Join(base, "file"), "file")
	makeTestLink(t, filepath.Join(root, "readme"), "../file")
	var skipped []string
	_, err := Init(t.Context(), root, InitOptions{IncludeLinks: true, Recursive: true, Exclude: []string{"apps/ignored"}, ReportSkippedLink: func(path, reason string) error { skipped = append(skipped, path); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(skipped, []string{"a-real", "apps/duplicate", "broken", "cycle", "parent"}) {
		t.Fatal(skipped)
	}
	cfg, err := LoadConfig(root)
	if err != nil || len(cfg.Repositories) != 2 || cfg.Repositories[0].Path != "apps/api" || cfg.Repositories[0].URL != "https://example.com/team/api.git" {
		t.Fatalf("%+v %v", cfg, err)
	}
	if strings.Contains(readTestFile(t, filepath.Join(root, "config.toml")), "secret") {
		t.Fatal("credentials saved")
	}
}

func TestManualBindingsUseExactPathsAndPreserveSharedCatalog(t *testing.T) {
	ctx := t.Context()
	root, err := CreateWith(t.TempDir(), "team", CreateOptions{Git: true})
	if err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a/api", "b/api"} {
		config.Repositories = append(config.Repositories, Repository{Name: "api", Path: name, URL: "git@example.test:" + name + ".git"})
	}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	shared := readTestFile(t, filepath.Join(root, "config.toml"))
	source := filepath.Join(t.TempDir(), "my-api")
	gitCommand(t, "init", "-q", source)
	if _, err := Bind(ctx, root, "api", source); err == nil {
		t.Fatal("bound ambiguous name")
	}
	if _, err := Bind(ctx, root, "a/api", root); err == nil {
		t.Fatal("accepted cycle")
	}
	if _, err := Bind(ctx, root, "a/api", source); err != nil {
		t.Fatal(err)
	}
	if _, err := Bind(ctx, root, "b/api", source); err == nil {
		t.Fatal("accepted duplicate")
	}
	dest := filepath.Join(root, "a/api")
	if _, err := Bind(ctx, root, "a/api", source); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(ctx, root, InitOptions{Recursive: true, IncludeLinks: true}); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || config.Repositories[0].Target == "" || config.Repositories[1].Target != "" {
		t.Fatalf("%+v %v", config, err)
	}
	if _, err := Unbind(root, "a/api"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Readlink(dest); err != nil {
		t.Fatal("unbind removed link")
	}
	if strings.Contains(readTestFile(t, filepath.Join(root, localConfigFile)), "bindings") {
		t.Fatal("stale binding")
	}
	if readTestFile(t, filepath.Join(root, "config.toml")) != shared {
		t.Fatal("changed team catalog")
	}
	if err := os.MkdirAll(filepath.Join(root, "b/api"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Bind(ctx, root, "b/api", source); err == nil {
		t.Fatal("overwrote directory")
	}
}

func TestInvalidBindingsDoNotRewriteFiles(t *testing.T) {
	root, err := Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	const valid = "[[bindings]]\nrepository='app'\ntarget='/any'\n"
	for _, input := range []string{valid + valid, valid + "unsupported=true\n", strings.Replace(valid, "/any", "relative", 1), strings.Replace(valid, "app", "../outside", 1)} {
		name := filepath.Join(root, localConfigFile)
		writeTestFile(t, name, input)
		if err := Sync(t.Context(), root, SyncOptions{}); err == nil {
			t.Fatalf("accepted %q", input)
		}
		if readTestFile(t, name) != input {
			t.Fatal("modified invalid file")
		}
	}
}
