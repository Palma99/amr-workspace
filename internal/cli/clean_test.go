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

func TestCleanCommand(t *testing.T) {
	root, err := workspace.Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"clean", "--dry-run"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "remove config.toml") || !strings.Contains(out.String(), "Dry run: no files changed.") {
		t.Fatalf("dry run output: %s", &out)
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal("dry run removed index")
	}
	out.Reset()
	if err := Run(context.Background(), []string{"clean"}, &out); err != nil || !strings.Contains(out.String(), "Removed: 6") {
		t.Fatalf("clean: %v: %s", err, &out)
	}
	if _, err := os.Stat(filepath.Join(root, "config.toml")); !os.IsNotExist(err) {
		t.Fatal("clean did not remove configuration")
	}
}

func TestCleanHelpAndInvalidArgs(t *testing.T) {
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"clean", "--help"}, &out); err != nil || !strings.Contains(out.String(), "--dry-run") {
		t.Fatalf("help: %v: %s", err, &out)
	}
	for _, args := range [][]string{{"clean", "extra"}, {"clean", "--unknown"}, {"clean"}} {
		out.Reset()
		if err := Run(context.Background(), args, &out); err == nil {
			t.Errorf("accepted %v outside a workspace", args)
		}
	}
}
