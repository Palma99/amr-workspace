package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceOperationalReadme(t *testing.T) {
	for _, command := range []string{"create", "init"} {
		t.Run(command, func(t *testing.T) {
			parent := t.TempDir()
			root := filepath.Join(parent, "platform")
			var err error
			if command == "create" {
				_, err = Create(parent, "platform")
			} else {
				if err := os.Mkdir(root, 0755); err != nil {
					t.Fatal(err)
				}
				_, err = Init(context.Background(), root, InitOptions{})
			}
			if err != nil {
				t.Fatal(err)
			}
			readme := readTestFile(t, filepath.Join(root, "README.md"))
			for _, want := range []string{"# platform", "amr-workspace sync", "amr-workspace update", "amr-workspace exclude", "config.local.toml", "descriptions", "AGENTS.md"} {
				if !strings.Contains(readme, want) {
					t.Errorf("README missing %q", want)
				}
			}
			custom := readme + "\n## Team notes\nKeep this guide.\n"
			writeTestFile(t, filepath.Join(root, "README.md"), custom)
			if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			if got := readTestFile(t, filepath.Join(root, "README.md")); got != custom {
				t.Fatal("init overwrote customized README")
			}
			if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			if got := readTestFile(t, filepath.Join(root, "README.md")); got != custom {
				t.Fatal("clean changed README")
			}
		})
	}
}

func TestInitPreservesExistingReadme(t *testing.T) {
	for _, linked := range []bool{false, true} {
		name := "regular"
		if linked {
			name = "symlink"
		}
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "workspace")
			if err := os.Mkdir(root, 0755); err != nil {
				t.Fatal(err)
			}
			readme := filepath.Join(root, "README.md")
			if linked {
				target := filepath.Join(t.TempDir(), "guide.md")
				writeTestFile(t, target, "Existing project documentation\n")
				if err := os.Symlink(target, readme); err != nil {
					t.Fatal(err)
				}
			} else {
				writeTestFile(t, readme, "Existing project documentation\n")
			}
			before, err := os.Lstat(readme)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			after, err := os.Lstat(readme)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(before, after) || readTestFile(t, readme) != "Existing project documentation\n" {
				t.Fatal("existing README was replaced")
			}
		})
	}
}

func TestFailedInitDoesNotCreateReadme(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, customAgentsFile), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(context.Background(), root, InitOptions{}); err == nil {
		t.Fatal("expected invalid custom instructions error")
	}
	for _, name := range []string{"README.md", "config.toml"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("failed init left %s: %v", name, err)
		}
	}
}
