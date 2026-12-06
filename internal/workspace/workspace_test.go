package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreate(t *testing.T) {
	parent := t.TempDir()
	root, err := Create(parent, "example")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"agents", "docs", "repositories", "config.toml", "agents.md"} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Errorf("missing %s: %v", path, err)
		}
	}
	index, err := os.ReadFile(filepath.Join(root, "agents.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(index), "# example\n") || !strings.Contains(string(index), "## Repositories\n") || strings.Contains(string(index), "{{") {
		t.Fatalf("agent instructions were not rendered correctly: %s", index)
	}
	if _, err := Create(parent, "example"); err == nil {
		t.Fatal("existing workspace must not be overwritten")
	}
	for _, name := range []string{"", ".", "..", "../escape", "/absolute", "-option"} {
		if _, err := Create(parent, name); err == nil {
			t.Errorf("accepted invalid name %q", name)
		}
	}
}

func TestAddLocalRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	parent := t.TempDir()
	source := filepath.Join(parent, "source.git")
	if output, err := exec.Command("git", "init", "--bare", source).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	root, err := Create(parent, "workspace")
	if err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(root, "agents.md")
	initial, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	original := string(initial) + "\nCustom agent guidance: keep this text.\n"
	if err := os.WriteFile(indexPath, []byte(original), 0644); err != nil {
		t.Fatal(err)
	}
	path, err := Add(context.Background(), filepath.Join(root, "docs"), "../../source.git", AddOptions{Description: "Source code"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(index), strings.Split(original, indexStart)[0]) || !strings.Contains(string(index), "Custom agent guidance: keep this text.") || strings.Contains(string(index), "[source]") || !strings.Contains(readTestFile(t, filepath.Join(root, "agents.local.md")), "[source](repositories/source/) — Source code") {
		t.Fatalf("unexpected index: %s", index)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].URL != source || config.Repositories[0].Description != "Source code" {
		t.Fatalf("unexpected registry: %+v, %v", config, err)
	}
	if _, err := Add(context.Background(), root, source, AddOptions{}); err == nil {
		t.Fatal("duplicate add must fail")
	}
	if _, err := Add(context.Background(), root, filepath.Join(parent, "missing.git"), AddOptions{}); err == nil {
		t.Fatal("missing source must fail")
	}
	after, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(index) {
		t.Fatal("failed add modified the index")
	}
	entries, err := os.ReadDir(filepath.Join(root, "repositories"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "source" {
		t.Fatalf("failed clone left files behind: %v, %v", entries, err)
	}
}

func TestRepositoryName(t *testing.T) {
	for source, want := range map[string]string{
		"https://example.com/team/project.git":    "project",
		"ssh://git@example.com/team/project.git/": "project",
		"git@example.com:team/project.git":        "project",
		"git@example.com:project.git":             "project",
		"../local/project":                        "project",
	} {
		got, err := repositoryName(source)
		if err != nil || got != want {
			t.Errorf("repositoryName(%q) = %q, %v; want %q", source, got, err, want)
		}
	}
	for _, source := range []string{"", "-option", "https://example.com/", ".."} {
		if _, err := repositoryName(source); err == nil {
			t.Errorf("accepted %q", source)
		}
	}
}
