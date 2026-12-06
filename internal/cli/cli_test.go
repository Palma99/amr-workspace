package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestHelpOutsideWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{nil, {"--help"}, {"help", "add"}, {"create", "--help"}, {"init", "--help"}, {"update", "--help"}, {"reorganize", "--help"}} {
		var out bytes.Buffer
		if err := Run(context.Background(), args, &out); err != nil {
			t.Fatalf("Run(%v): %v", args, err)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Errorf("Run(%v) missing help: %s", args, &out)
		}
	}
}

func TestInvalidArgumentsDoNotCreateWorkspace(t *testing.T) {
	parent := t.TempDir()
	t.Chdir(parent)
	for _, args := range [][]string{
		{"unknown"}, {"create"}, {"create", "one", "two"},
		{"add"}, {"add", "one", "two"}, {"create", "--unknown"},
		{"init", "one", "two"}, {"init", "--unknown"},
		{"update", "one"}, {"update", "--unknown"},
		{"reorganize", "one"}, {"reorganize", "--unknown"},
	} {
		var out bytes.Buffer
		if err := Run(context.Background(), args, &out); err == nil {
			t.Errorf("Run(%v) should fail", args)
		}
		if out.Len() != 0 {
			t.Errorf("Run(%v) printed an error already handled by main: %s", args, &out)
		}
	}
	// This must succeed: invalid invocations must not have created 'one'.
	if _, err := workspace.Create(parent, "one"); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateCommand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root, err := workspace.Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"update"}, &out); err != nil || !strings.Contains(out.String(), "No repositories registered.") {
		t.Fatalf("empty update: %v: %s", err, &out)
	}
	dir := filepath.Join(root, "service")
	if output, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	if err := os.WriteFile(filepath.Join(dir, "work.txt"), []byte("unfinished work"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Init(context.Background(), root, workspace.InitOptions{}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run(context.Background(), []string{"update"}, &out); err != nil || !strings.Contains(out.String(), "skipped service") || !strings.Contains(out.String(), "skipped: 1, failed: 0") {
		t.Fatalf("dirty update: %v: %s", err, &out)
	}
	configPath := filepath.Join(root, "config.toml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n[[repositories]]\nname = 'missing'\npath = 'missing'\n")...)
	if err := os.WriteFile(configPath, data, 0644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := Run(context.Background(), []string{"update"}, &out); err == nil || !strings.Contains(out.String(), "failed missing") || !strings.Contains(out.String(), "skipped: 1, failed: 1") {
		t.Fatalf("partial failure: %v: %s", err, &out)
	}
}

func TestInitAndAddCommands(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "existing workspace")
	if output, err := exec.Command("git", "init", "-q", filepath.Join(root, "apps", "backend")).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	t.Chdir(parent)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"init", root, "--recursive", "--name", "platform"}, &out); err != nil {
		t.Fatal(err)
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || config.Name != "platform" || len(config.Repositories) != 1 || config.Repositories[0].Path != "apps/backend" {
		t.Fatalf("init config: %+v, %v", config, err)
	}
	source := filepath.Join(parent, "library.git")
	if output, err := exec.Command("git", "init", "--bare", source).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	t.Chdir(filepath.Join(root, "apps", "backend"))
	if err := Run(context.Background(), []string{"add", source, "--description", "Shared domain types"}, &out); err != nil {
		t.Fatal(err)
	}
	config, err = workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 2 || config.Repositories[1].Description != "Shared domain types" || config.Repositories[1].URL != source {
		t.Fatalf("add config: %+v, %v", config, err)
	}
	// An omitted directory must select the current workspace and remain repeatable.
	t.Chdir(root)
	if err := Run(context.Background(), []string{"init"}, &out); err != nil {
		t.Fatal(err)
	}
}

func TestCreateCommand(t *testing.T) {
	parent := t.TempDir()
	t.Chdir(parent)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"create", "demo"}, &out); err != nil {
		t.Fatal(err)
	}
	config, err := workspace.LoadConfig(filepath.Join(parent, "demo"))
	if err != nil || config.Name != "demo" || config.Version != 1 {
		t.Fatalf("config = %+v, error = %v", config, err)
	}
	if !strings.Contains(out.String(), "Created workspace:") {
		t.Fatalf("unexpected output: %s", &out)
	}
}

func TestAddLinkCommand(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	source := filepath.Join(t.TempDir(), "external")
	if output, err := exec.Command("git", "init", "-q", source).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}
	root, err := workspace.Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"add", source, "--link", "--description", "External project"}, &out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(root, "repositories", "external"))
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("CLI did not create a symlink: %v, %v", info, err)
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Type != "symlink" || config.Repositories[0].Description != "External project" {
		t.Fatalf("link config: %+v, %v", config, err)
	}
}
