package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestHelpOutsideWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{nil, {"--help"}, {"help", "add"}, {"create", "--help"}} {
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
