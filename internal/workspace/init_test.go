package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitCommand(t *testing.T, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	output, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInitDiscoversRepositoriesInPlace(t *testing.T) {
	root := t.TempDir()
	api := filepath.Join(root, "api")
	gitCommand(t, "init", "-q", api)
	gitCommand(t, "-C", api, "remote", "add", "origin", "https://user:secret@example.com/team/api.git?token=hidden#fragment")
	writeTestFile(t, filepath.Join(api, "untracked.txt"), "preserve me")
	before := gitCommand(t, "-C", api, "status", "--porcelain")
	web := filepath.Join(root, "web")
	gitCommand(t, "init", "-q", web) // Repositories without a remote remain valid.
	writeTestFile(t, filepath.Join(root, customAgentsFile), "# Custom instructions\nKeep this exactly.\n")
	if _, err := Init(context.Background(), root, InitOptions{Name: "existing"}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 2 {
		t.Fatalf("config: %+v, %v", config, err)
	}
	if config.Repositories[0].Path != "api" || config.Repositories[0].URL != "https://example.com/team/api.git" || config.Repositories[1].Path != "web" || config.Repositories[1].URL != "" {
		t.Fatalf("unexpected repositories: %+v", config.Repositories)
	}
	index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(index, "# Custom instructions\nKeep this exactly.\n") || !strings.Contains(index, "[api](api/)") || strings.Contains(index, "https:") {
		t.Fatalf("unexpected index: %s", index)
	}
	stored := readTestFile(t, filepath.Join(root, "config.toml"))
	if strings.Contains(stored, "secret") || strings.Contains(stored, "hidden") {
		t.Fatal("stored remote contains credentials")
	}
	if after := gitCommand(t, "-C", api, "status", "--porcelain"); after != before {
		t.Fatalf("Git status changed: %q -> %q", before, after)
	}
	if got := readTestFile(t, filepath.Join(api, "untracked.txt")); got != "preserve me" {
		t.Fatalf("repository content changed: %q", got)
	}
	if found, err := Find(api); err != nil || found != root {
		t.Fatalf("Find = %q, %v", found, err)
	}
	if _, err := os.Stat(filepath.Join(root, "repositories")); !os.IsNotExist(err) {
		t.Fatalf("init unexpectedly created repositories/: %v", err)
	}
}

func TestInitScanDepthAndWorktree(t *testing.T) {
	root := t.TempDir()
	gitCommand(t, "init", "-q", filepath.Join(root, "api"))
	gitCommand(t, "init", "-q", filepath.Join(root, "api", "nested"))
	gitCommand(t, "init", "-q", filepath.Join(root, "apps", "web"))
	gitCommand(t, "init", "-q", filepath.Join(root, "repositories", "library"))
	gitCommand(t, "init", "-q", filepath.Join(root, "node_modules", "ignored"))
	external := filepath.Join(t.TempDir(), "external")
	gitCommand(t, "init", "-q", external)
	gitCommand(t, "-C", external, "-c", "user.name=AMR Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null", "commit", "--no-gpg-sign", "--allow-empty", "-m", "initial")
	gitCommand(t, "-C", external, "worktree", "add", "--detach", filepath.Join(root, "checkout"))
	if err := os.Symlink(external, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 3 {
		t.Fatalf("nonrecursive discovery: %+v, %v", config, err)
	}
	if _, err := Init(context.Background(), root, InitOptions{Recursive: true}); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.Repositories) != 4 {
		t.Fatalf("recursive discovery: %+v, %v", config, err)
	}
	paths := make(map[string]bool)
	for _, repo := range config.Repositories {
		paths[repo.Path] = true
	}
	for _, want := range []string{"api", "checkout", "apps/web", "repositories/library"} {
		if !paths[want] {
			t.Errorf("missing repository %s", want)
		}
	}
}

func TestInitRefreshPreservesManualContentAndConfig(t *testing.T) {
	root := t.TempDir()
	gitCommand(t, "init", "-q", filepath.Join(root, "backend"))
	writeTestFile(t, filepath.Join(root, "config.toml"), `version = 1
name = "platform"

[[repositories]]
name = "backend"
path = "backend"
url = "git@example.com:team/backend.git"
description = "API and business logic"

[custom]
enabled = true
`)
	writeTestFile(t, filepath.Join(root, customAgentsFile), "Custom instructions.\nFooter.\n")
	if _, err := Init(context.Background(), root, InitOptions{Adopt: true}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Description != "API and business logic" || config.Repositories[0].URL != "git@example.com:team/backend.git" {
		t.Fatalf("manual metadata lost: %+v, %v", config, err)
	}
	configText := readTestFile(t, filepath.Join(root, "config.toml"))
	if !strings.Contains(configText, "[custom]") || !strings.Contains(configText, "enabled = true") {
		t.Fatal("custom config was lost")
	}
	index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(index, "Custom instructions.\nFooter.\n") || !strings.Contains(index, "[backend](backend/) — API and business logic") || strings.Contains(index, "stale entry") {
		t.Fatalf("unexpected refreshed index: %s", index)
	}
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if next := readTestFile(t, filepath.Join(root, "AGENTS.md")); next != index {
		t.Fatal("repeated init duplicated or changed index entries")
	}
	if next := readTestFile(t, filepath.Join(root, "config.toml")); next != configText {
		t.Fatal("repeated init changed the config")
	}
	gitCommand(t, "init", "-q", filepath.Join(root, "new-project"))
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.Repositories) != 2 {
		t.Fatalf("new repository not discovered: %+v, %v", config, err)
	}
}

func TestInitConflictsDoNotOverwriteFiles(t *testing.T) {
	for _, scenario := range []string{"unrelated config", "index directory", "custom directory", "docs file"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			switch scenario {
			case "unrelated config":
				writeTestFile(t, filepath.Join(root, "config.toml"), "unrelated = true\n")
			case "index directory":
				if err := os.Mkdir(filepath.Join(root, "AGENTS.md"), 0755); err != nil {
					t.Fatal(err)
				}
			case "custom directory":
				if err := os.Mkdir(filepath.Join(root, customAgentsFile), 0755); err != nil {
					t.Fatal(err)
				}
			case "docs file":
				writeTestFile(t, filepath.Join(root, "docs"), "Not a directory")
			}
			if _, err := Init(context.Background(), root, InitOptions{}); err == nil {
				t.Fatal("expected conflict error")
			}
			if scenario == "unrelated config" {
				if got := readTestFile(t, filepath.Join(root, "config.toml")); got != "unrelated = true\n" {
					t.Fatal("config overwritten")
				}
			} else if _, err := os.Stat(filepath.Join(root, "config.toml")); !os.IsNotExist(err) {
				t.Fatalf("failed init left a config: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
				t.Fatalf("failed init left a support directory: %v", err)
			}
		})
	}
}

func TestAddToInitializedWorkspaceAndRollback(t *testing.T) {
	root := t.TempDir()
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "source.git")
	gitCommand(t, "init", "--bare", source)
	if _, err := Add(context.Background(), root, source, AddOptions{Description: "Shared code"}); err != nil {
		t.Fatal(err)
	}
	// Invalid custom metadata must prevent config changes and roll back the new clone.
	if err := os.Mkdir(filepath.Join(root, customAgentsFile), 0755); err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, filepath.Join(root, "config.toml"))
	other := filepath.Join(t.TempDir(), "other.git")
	gitCommand(t, "init", "--bare", other)
	if _, err := Add(context.Background(), root, other, AddOptions{}); err == nil {
		t.Fatal("Add accepted invalid markers")
	}
	if got := readTestFile(t, filepath.Join(root, "config.toml")); got != before {
		t.Fatal("failed add modified config")
	}
	if _, err := os.Stat(filepath.Join(root, "repositories", "other")); !os.IsNotExist(err) {
		t.Fatalf("failed add left a clone: %v", err)
	}
}

func TestSanitizeRemote(t *testing.T) {
	for input, want := range map[string]string{
		"https://token@example.com/a.git":                      "https://example.com/a.git",
		"https://user:password@example.com/a.git?token=hidden": "https://example.com/a.git",
		"ssh://git:password@example.com/team/a.git":            "ssh://git@example.com/team/a.git",
		"git@example.com:team/a.git":                           "git@example.com:team/a.git",
		"/local/repo":                                          "/local/repo",
		"":                                                     "",
	} {
		got, err := sanitizeRemote(input)
		if err != nil || got != want {
			t.Errorf("sanitizeRemote returned %q, %v; want %q", got, err, want)
		}
	}
}
