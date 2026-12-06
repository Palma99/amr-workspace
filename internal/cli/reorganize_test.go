package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestReorganizeCommand(t *testing.T) {
	root := t.TempDir()
	initTestRepositories(t, root, "one", "apps/two")
	if _, err := workspace.Init(context.Background(), root, workspace.InitOptions{Recursive: true}); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"reorganize", "--dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Planned: 2, moved: 0") || !strings.Contains(out.String(), "Dry run: no files changed.") {
		t.Fatalf("dry run output: %s", &out)
	}
	if _, err := os.Stat(filepath.Join(root, "repositories")); !os.IsNotExist(err) {
		t.Fatal("dry run created repositories/")
	}
	out.Reset()
	if err := Run(context.Background(), []string{"reorganize"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "moved: 2") {
		t.Fatalf("move output: %s", &out)
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 2 {
		t.Fatalf("config: %+v, %v", config, err)
	}
	for _, repo := range config.Repositories {
		if !strings.HasPrefix(repo.Path, "repositories/") {
			t.Errorf("path was not updated: %+v", repo)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(repo.Path), ".git")); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if err := Run(context.Background(), []string{"reorganize"}, &out); err != nil || !strings.Contains(out.String(), "unchanged: 2") {
		t.Fatalf("repeat: %v: %s", err, &out)
	}
}
