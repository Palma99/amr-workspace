package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func runDocsCommand(t *testing.T, ctx context.Context, input string, args ...string) (string, error) {
	t.Helper()
	command := newRootCommand()
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetIn(strings.NewReader(input))
	command.SetArgs(args)
	err := command.ExecuteContext(ctx)
	return out.String(), err
}

func TestDocsAddPromptsAndAcceptsScriptArguments(t *testing.T) {
	root, err := workspace.Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, ".agents"))
	output, err := runDocsCommand(t, context.Background(), "architecture/overview.md\nArchitecture and cross-repository dependencies\n", "docs", "add")
	if err != nil {
		t.Fatalf("interactive add: %v: %s", err, output)
	}
	for _, want := range []string{"Documentation file (relative to docs/)", "Description (when should an agent read this document?)", "Registered documentation: docs/architecture/overview.md"} {
		if !strings.Contains(output, want) {
			t.Fatalf("missing %q: %s", want, output)
		}
	}
	output, err = runDocsCommand(t, context.Background(), "", "doc", "add", "docs/architecture/overview.md", "--description", "Updated architecture guide")
	if err != nil || strings.Contains(output, "Documentation file (") || strings.Contains(output, "Description (") {
		t.Fatalf("script add: %v: %s", err, output)
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Documentation) != 1 || config.Documentation[0].Description != "Updated architecture guide" {
		t.Fatalf("config: %+v, %v", config, err)
	}
	output, err = runDocsCommand(t, context.Background(), "API contracts\n", "docs", "add", "contracts.md")
	if err != nil || strings.Contains(output, "Documentation file (") || !strings.Contains(output, "Description (") {
		t.Fatalf("description prompt: %v: %s", err, output)
	}
}

func TestDocsInputFailureDoesNotCreateDocumentOrChangeMetadata(t *testing.T) {
	for _, scenario := range []string{"path EOF", "description EOF", "empty description", "invalid path", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			root, err := workspace.Create(t.TempDir(), "workspace")
			if err != nil {
				t.Fatal(err)
			}
			t.Chdir(root)
			before, err := os.ReadFile(filepath.Join(root, "config.toml"))
			if err != nil {
				t.Fatal(err)
			}
			indexBefore, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"docs", "add"}
			input := ""
			ctx := context.Background()
			switch scenario {
			case "description EOF":
				input = "nested/file.md\n"
			case "empty description":
				input = "nested/file.md\n\n"
			case "invalid path":
				args = append(args, "../escape.md", "--description", "Description")
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			_, err = runDocsCommand(t, ctx, input, args...)
			if err == nil {
				t.Fatal("expected input failure")
			}
			if scenario == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel: %v", err)
			}
			after, err := os.ReadFile(filepath.Join(root, "config.toml"))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("metadata changed: %v", err)
			}
			indexAfter, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
			if err != nil || !bytes.Equal(indexBefore, indexAfter) {
				t.Fatalf("index changed: %v", err)
			}
			entries, err := os.ReadDir(filepath.Join(root, "docs"))
			if err != nil || len(entries) != 0 {
				t.Fatalf("partial files: %v, %v", entries, err)
			}
		})
	}
}

func TestDocsHelpOutsideWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{{"docs", "--help"}, {"docs", "add", "--help"}} {
		output, err := runDocsCommand(t, context.Background(), "", args...)
		if err != nil || !strings.Contains(output, "Usage:") {
			t.Fatalf("help %v: %v: %s", args, err, output)
		}
	}
	output, err := runDocsCommand(t, context.Background(), "", "docs", "add")
	if err == nil || output != "" {
		t.Fatalf("prompted outside workspace: %v: %s", err, output)
	}
}
