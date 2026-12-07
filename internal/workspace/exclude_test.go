package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExcludeRegisteredRepositoryPersistsAndCanBeRemoved(t *testing.T) {
	for _, kind := range []string{"local", "shared"} {
		t.Run(kind, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "workspace")
			repo := filepath.Join(root, "apps", "backend")
			gitCommand(t, "init", "-q", repo)
			if kind == "shared" {
				gitCommand(t, "-C", repo, "remote", "add", "origin", "https://example.com/backend.git")
			}
			writeTestFile(t, filepath.Join(repo, "work.txt"), "unfinished work")
			ctx := context.Background()
			if _, err := Init(ctx, root, InitOptions{Recursive: true}); err != nil {
				t.Fatal(err)
			}
			for _, reference := range []string{"backend", "apps/backend"} {
				if excluded, err := ExcludeRepository(repo, reference, false); err != nil || excluded != "apps/backend" {
					t.Fatalf("exclude %q: %q, %v", reference, excluded, err)
				}
			}
			if _, err := Init(ctx, root, InitOptions{Recursive: true, Describe: func(Repository) (string, error) {
				t.Fatal("excluded repository prompted for description")
				return "", nil
			}}); err != nil {
				t.Fatal(err)
			}
			config, err := LoadConfig(root)
			if err != nil || len(config.Repositories) != 0 || len(config.ExcludedRepositories) != 1 || config.ExcludedRepositories[0] != "apps/backend" {
				t.Fatalf("config: %+v, %v", config, err)
			}
			if got := readTestFile(t, filepath.Join(repo, "work.txt")); got != "unfinished work" {
				t.Fatalf("work changed: %q", got)
			}
			if !strings.Contains(readTestFile(t, filepath.Join(root, ".gitignore")), "/apps/backend/") {
				t.Fatal("excluded path lost Git ignore rule")
			}
			for _, index := range []string{"AGENTS.md", localIndexFile} {
				data, err := os.ReadFile(filepath.Join(root, index))
				if err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
				if strings.Contains(string(data), "apps/backend") {
					t.Fatalf("repository remains in %s", index)
				}
			}
			if _, err := ExcludeRepository(root, "apps/backend", true); err != nil {
				t.Fatal(err)
			}
			if _, err := Init(ctx, root, InitOptions{Recursive: true}); err != nil {
				t.Fatal(err)
			}
			config, err = LoadConfig(root)
			if err != nil || len(config.Repositories) != 1 || len(config.ExcludedRepositories) != 0 {
				t.Fatalf("rediscovery: %+v, %v", config, err)
			}
		})
	}
}

func TestInitExclusionSkipsSubtreesAndPreservesSiblings(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	for _, name := range []string{"apps/scratch/child", "apps/scratchpad"} {
		gitCommand(t, "init", "-q", filepath.Join(root, name))
	}
	options := InitOptions{Recursive: true, Exclude: []string{"./apps/scratch/", "apps/scratch", "future"}}
	for range 2 {
		if _, err := Init(context.Background(), root, options); err != nil {
			t.Fatal(err)
		}
		config, err := LoadConfig(root)
		if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Path != "apps/scratchpad" || len(config.ExcludedRepositories) != 2 {
			t.Fatalf("config: %+v, %v", config, err)
		}
	}
}

func TestInvalidExclusionDoesNotWrite(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, filepath.Join(root, "config.toml"))
	for _, value := range []string{"", ".", "../outside", "/absolute", "apps/*", "apps\\repo", "apps\nrepo"} {
		if _, err := ExcludeRepository(root, value, false); err == nil {
			t.Errorf("accepted %q", value)
		}
		if _, err := Init(context.Background(), root, InitOptions{Exclude: []string{value}}); err == nil {
			t.Errorf("init accepted %q", value)
		}
	}
	if got := readTestFile(t, filepath.Join(root, "config.toml")); got != before {
		t.Fatal("invalid exclusion changed config")
	}
}
