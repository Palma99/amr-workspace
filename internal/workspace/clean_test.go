package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanGeneratedWorkspaceAndDryRun(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	beforeConfig := readTestFile(t, filepath.Join(root, "config.toml"))
	beforeIndex := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	beforeInfo, err := os.Stat(filepath.Join(root, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	var results []CleanResult
	if err := Clean(context.Background(), root, CleanOptions{DryRun: true}, func(result CleanResult) error {
		results = append(results, result)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(results) != 6 || readTestFile(t, filepath.Join(root, "config.toml")) != beforeConfig || readTestFile(t, filepath.Join(root, "AGENTS.md")) != beforeIndex {
		t.Fatalf("dry run changed metadata: %+v", results)
	}
	if info, err := os.Stat(filepath.Join(root, "config.toml")); err != nil || !info.ModTime().Equal(beforeInfo.ModTime()) {
		t.Fatal("dry run rewrote config.toml")
	}
	for _, name := range []string{"agents", "docs", "repositories"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Fatalf("dry run removed %s", name)
		}
	}
	if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 || entries[0].Name() != "README.md" {
		t.Fatalf("expected only the operational README to remain: %v, %v", entries, err)
	}
}

func TestCleanPreservesProjectsContentAndLinks(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"backend", "repositories/library"} {
		gitCommand(t, "init", "-q", filepath.Join(root, path))
	}
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "external")
	gitCommand(t, "init", "-q", external)
	writeTestFile(t, filepath.Join(external, "keep.txt"), "external work")
	if _, err := Add(context.Background(), root, external, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "backend", "work.txt"), "unfinished work")
	writeTestFile(t, filepath.Join(root, "docs", "notes.md"), "user notes")
	writeTestFile(t, filepath.Join(root, "agents", "skill.md"), "user skill")
	before := gitCommand(t, "-C", filepath.Join(root, "backend"), "status", "--porcelain")
	if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"backend/.git", "repositories/library/.git", "repositories/external/.git"} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("project removed: %s: %v", path, err)
		}
	}
	if readTestFile(t, filepath.Join(root, "backend", "work.txt")) != "unfinished work" || readTestFile(t, filepath.Join(external, "keep.txt")) != "external work" || readTestFile(t, filepath.Join(root, "docs", "notes.md")) != "user notes" || readTestFile(t, filepath.Join(root, "agents", "skill.md")) != "user skill" {
		t.Fatal("user content changed")
	}
	if after := gitCommand(t, "-C", filepath.Join(root, "backend"), "status", "--porcelain"); after != before {
		t.Fatal("repository working tree changed")
	}
	if info, err := os.Lstat(filepath.Join(root, "repositories", "external")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("project link removed")
	}
}

func TestCleanPreservesCustomInstructions(t *testing.T) {
	for _, scenario := range []string{"existing instructions", "appended instructions", "edited template", "no markers"} {
		t.Run(scenario, func(t *testing.T) {
			root := t.TempDir()
			indexPath := filepath.Join(root, "AGENTS.md")
			if scenario == "existing instructions" {
				writeTestFile(t, indexPath, "# My instructions\nKeep this.\n")
			}
			if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
				t.Fatal(err)
			}
			switch scenario {
			case "appended instructions":
				writeTestFile(t, indexPath, readTestFile(t, indexPath)+"\n# My instructions\nKeep this.\n")
			case "edited template":
				writeTestFile(t, indexPath, strings.Replace(readTestFile(t, indexPath), "This workspace groups", "Keep this. This workspace groups", 1))
			case "no markers":
				writeTestFile(t, indexPath, "# My instructions\nKeep this.\n")
			}
			if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			remaining := readTestFile(t, indexPath)
			if !strings.Contains(remaining, "Keep this.") || strings.Contains(remaining, indexStart) || strings.Contains(remaining, indexEnd) {
				t.Fatalf("custom instructions lost or AMR section remains: %s", remaining)
			}
			if scenario != "edited template" && strings.Contains(remaining, "Selecting repositories for a task") {
				t.Fatal("recognized generated boilerplate remains")
			}
		})
	}
}

func TestCleanInvalidMarkersAndMetadataLinksDoNotWrite(t *testing.T) {
	for _, scenario := range []string{"invalid markers", "index symlink", "config symlink", "unrelated config"} {
		t.Run(scenario, func(t *testing.T) {
			root, err := Create(t.TempDir(), "workspace")
			if err != nil {
				t.Fatal(err)
			}
			indexPath, configPath := filepath.Join(root, "AGENTS.md"), filepath.Join(root, "config.toml")
			switch scenario {
			case "invalid markers":
				writeTestFile(t, indexPath, "Keep this\n"+indexStart)
			case "unrelated config":
				writeTestFile(t, configPath, "unrelated = true\n")
			default:
				path := configPath
				if scenario == "index symlink" {
					path = indexPath
				}
				target := filepath.Join(t.TempDir(), "target")
				if err := os.Rename(path, target); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
			}
			configBefore, indexBefore := readTestFile(t, configPath), readTestFile(t, indexPath)
			if err := Clean(context.Background(), root, CleanOptions{}, nil); err == nil {
				t.Fatal("invalid metadata accepted")
			}
			if readTestFile(t, configPath) != configBefore || readTestFile(t, indexPath) != indexBefore {
				t.Fatal("metadata changed after a preflight error")
			}
		})
	}
}

func TestCleanRollbackOnConfigRemovalFailure(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	indexPath, configPath := filepath.Join(root, "AGENTS.md"), filepath.Join(root, "config.toml")
	if err := os.Chmod(indexPath, 0600); err != nil {
		t.Fatal(err)
	}
	index, err := readState(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	config, err := readState(configPath)
	if err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("cannot remove configuration")
	err = applyCleanMetadata(context.Background(), root, config, index, nil, func(path string) error {
		if path == configPath {
			return sentinel
		}
		return os.Remove(path)
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("unexpected error: %v", err)
	}
	if readTestFile(t, indexPath) != string(index.data) || readTestFile(t, configPath) != string(config.data) {
		t.Fatal("metadata was not restored")
	}
	if info, err := os.Stat(indexPath); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("index permissions were not restored")
	}
}

func TestCleanRequiresWorkspaceRootAndHandlesMissingIndex(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if err := Clean(context.Background(), filepath.Join(root, "docs"), CleanOptions{}, nil); err == nil {
		t.Fatal("clean selected an ancestor workspace")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Clean(ctx, root, CleanOptions{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "config.toml")); !os.IsNotExist(err) {
		t.Fatal("clean left config.toml when AGENTS.md was missing")
	}
}
