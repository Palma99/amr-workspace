package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func publishSelectionWorkspace(t *testing.T) string {
	t.Helper()
	remotes := teamGit(t)
	for _, name := range []string{"web", "api"} {
		publish(t, remotes, name)
	}
	root, err := CreateWith(t.TempDir(), "team", CreateOptions{Git: true, Integrations: []string{"claude", "gemini"}})
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Version: configVersion, Name: "team", Integrations: []string{"claude", "gemini"}, Repositories: []Repository{
		{Name: "web", Path: "apps/web", URL: "git@example.com:team/web.git", Tags: []string{"frontend"}},
		{Name: "api", Path: "platform/api", URL: "git@example.com:team/api.git", Tags: []string{"platform"}},
	}}
	writeTestFile(t, filepath.Join(root, customAgentsFile), "Use the team conventions. {{ untouched }}\n")
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "-C", root, "add", ".")
	gitCommand(t, "-C", root, "commit", "-qm", "workspace")
	return root
}

func TestCloneLocalSelectionPersistsWithoutChangingSharedFiles(t *testing.T) {
	for _, interactive := range []bool{false, true} {
		t.Run(map[bool]string{false: "explicit", true: "selector"}[interactive], func(t *testing.T) {
			source := publishSelectionWorkspace(t)
			options := CloneOptions{Exclude: []string{"api"}}
			if interactive {
				options.Exclude = nil
				options.Select = func(repos []Repository) ([]string, error) {
					if len(repos) != 2 || repos[1].Path != "platform/api" {
						t.Fatalf("catalog: %+v", repos)
					}
					return []string{"platform/api"}, nil
				}
			}
			root, err := Clone(context.Background(), t.TempDir(), source, "mine", options)
			if err != nil {
				t.Fatal(err)
			}
			config, err := LoadConfig(root)
			if err != nil || len(config.Repositories) != 2 || !reflect.DeepEqual(config.LocalExcludedRepositories, []string{"platform/api"}) {
				t.Fatalf("config: %+v, %v", config, err)
			}
			if _, err := os.Stat(filepath.Join(root, "platform/api")); !os.IsNotExist(err) {
				t.Fatal("excluded repository cloned")
			}
			for _, name := range []string{"config.toml", ".gitignore", customAgentsFile, "CLAUDE.md", "GEMINI.md"} {
				if readTestFile(t, filepath.Join(root, name)) != readTestFile(t, filepath.Join(source, name)) {
					t.Fatalf("shared file changed: %s", name)
				}
			}
			if status := gitCommand(t, "-C", root, "status", "--porcelain"); status != "" {
				t.Fatalf("dirty workspace: %s", status)
			}
			index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
			if strings.Contains(index, "[api]") || !strings.Contains(index, "[web](apps/web/)") || strings.Contains(index, "not available locally") || !strings.Contains(index, "{{ untouched }}") {
				t.Fatalf("index: %s", index)
			}
			// A tag must not override local exclusions or mistake an excluded tag for a typo.
			if err := Sync(context.Background(), root, SyncOptions{Tags: []string{"platform"}, Update: true}); err != nil {
				t.Fatal(err)
			}
			if err := Update(context.Background(), root, UpdateOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			if _, err := Init(context.Background(), root, InitOptions{Recursive: true}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "platform/api")); !os.IsNotExist(err) {
				t.Fatal("exclusion did not persist")
			}
			if _, err := ExcludeLocalRepository(root, "api", true); err != nil {
				t.Fatal(err)
			}
			if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "platform/api/.git")); err != nil {
				t.Fatal(err)
			}
			if _, err := ExcludeLocalRepository(root, "api", false); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(root, "platform/api/work.txt"), "keep work")
			if _, err := Init(context.Background(), root, InitOptions{Recursive: true, Describe: func(repo Repository) (string, error) {
				if repo.Name == "api" {
					t.Fatal("excluded repository prompted")
				}
				return repo.Description, nil
			}}); err != nil {
				t.Fatal(err)
			}
			results, err := collectReorganization(context.Background(), root, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, result := range results {
				if result.Repository.Name == "api" && result.Status != ReorganizeSkipped {
					t.Fatalf("excluded repository moved: %+v", result)
				}
			}
			if readTestFile(t, filepath.Join(root, "platform/api/work.txt")) != "keep work" {
				t.Fatal("work changed")
			}
		})
	}
}

func TestLocalExclusionsAndPersonalRepositoriesRoundTrip(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Version: configVersion, Name: "workspace", Repositories: []Repository{
		{Name: "api", Path: "apps/api"}, {Name: "child", Path: "apps/api/child"}, {Name: "mine", Path: "mine", Local: true},
	}}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, filepath.Join(root, "config.toml"))
	for range 2 {
		if _, err := ExcludeLocalRepository(root, "api", false); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := LoadConfig(root)
	if err != nil || len(loaded.Repositories) != 3 || len(loaded.activeRepositories()) != 2 || len(loaded.LocalExcludedRepositories) != 1 {
		t.Fatalf("roundtrip: %+v, %v", loaded, err)
	}
	if readTestFile(t, filepath.Join(root, "config.toml")) != before {
		t.Fatal("shared catalog changed")
	}
	if _, err := ExcludeLocalRepository(root, "../outside", false); err == nil {
		t.Fatal("path outside the workspace accepted")
	}
	for _, input := range []string{"../outside", ".", "/absolute", "apps/*", ""} {
		writeTestFile(t, filepath.Join(root, localConfigFile), "excluded_repositories = [\""+input+"\"]\n")
		if _, err := LoadConfig(root); err == nil {
			t.Fatalf("accepted exclusion %q", input)
		}
	}
	// New catalog entries are included; stale paths can be removed explicitly.
	config.LocalExcludedRepositories = []string{"deleted/path"}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	if _, err := ExcludeLocalRepository(root, "deleted/path", true); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadConfig(root)
	if err != nil || len(loaded.LocalExcludedRepositories) != 0 {
		t.Fatalf("stale exclusion: %+v, %v", loaded, err)
	}
}

func TestCloneSelectionCancellationAndInvalidReferences(t *testing.T) {
	source := publishSelectionWorkspace(t)
	for _, scenario := range []string{"cancel", "typo", "all"} {
		t.Run(scenario, func(t *testing.T) {
			options := CloneOptions{}
			sentinel := errors.New("selection cancelled")
			switch scenario {
			case "cancel":
				options.Select = func([]Repository) ([]string, error) { return nil, sentinel }
			case "typo":
				options.Exclude = []string{"typo"}
			case "all":
				options.Exclude = []string{"web", "api"}
			}
			root, err := Clone(context.Background(), t.TempDir(), source, "copy", options)
			if scenario == "all" {
				if err != nil {
					t.Fatal(err)
				}
				config, err := LoadConfig(root)
				if err != nil || len(config.activeRepositories()) != 0 {
					t.Fatalf("all: %+v, %v", config, err)
				}
			} else if err == nil {
				t.Fatal("expected selection error")
			}
			if scenario == "cancel" && !errors.Is(err, sentinel) {
				t.Fatalf("cancel: %v", err)
			}
			for _, p := range []string{"apps/web", "platform/api"} {
				if _, err := os.Stat(filepath.Join(root, p)); !os.IsNotExist(err) {
					t.Fatal("child cloned before selection")
				}
			}
			if scenario != "all" {
				if _, err := os.Stat(filepath.Join(root, localConfigFile)); !os.IsNotExist(err) {
					t.Fatal("partial selection persisted")
				}
			}
		})
	}
}

func TestGeneratedAgentsRefreshesCustomInstructionsAndMissingState(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Version: configVersion, Name: "workspace", Repositories: []Repository{{Name: "missing", Path: "missing"}}}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, customAgentsFile), "Team instructions v1\n")
	writeTestFile(t, filepath.Join(root, "AGENTS.md"), "direct edit must be replaced")
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if !strings.Contains(index, "not available locally") || !strings.Contains(index, "Team instructions v1") || strings.Contains(index, "direct edit") {
		t.Fatalf("index: %s", index)
	}
	writeTestFile(t, filepath.Join(root, customAgentsFile), "Team instructions v2\n")
	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "init", "-q", filepath.Join(root, "missing"))
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	index = readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if strings.Contains(index, "not available locally") || strings.Contains(index, "instructions v1") || !strings.Contains(index, "instructions v2") {
		t.Fatalf("index: %s", index)
	}
}

func TestSyncRefreshesAvailabilityAfterPartialCloneFailure(t *testing.T) {
	remotes := teamGit(t)
	publish(t, remotes, "web")
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Version: configVersion, Name: "workspace", Repositories: []Repository{
		{Name: "web", Path: "web", URL: "git@example.com:team/web.git"},
		{Name: "api", Path: "api", URL: filepath.Join(t.TempDir(), "missing.git")},
	}}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	var results []SyncResult
	err = Sync(context.Background(), root, SyncOptions{Report: func(result SyncResult) error { results = append(results, result); return nil }})
	if err == nil || len(results) != 2 || results[0].Status != SyncCloned || results[1].Status != SyncFailed {
		t.Fatalf("results: %+v, %v", results, err)
	}
	index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if strings.Count(index, "(not available locally; run amr-workspace sync)") != 1 || !strings.Contains(index, "[api](api/) — Description not set. (not available locally") {
		t.Fatalf("stale availability: %s", index)
	}
}

func TestUnregisteredLocalExclusionSkipsInitAndPreservesSharedFiles(t *testing.T) {
	teamGit(t)
	root, err := CreateWith(t.TempDir(), "workspace", CreateOptions{Git: true})
	if err != nil {
		t.Fatal(err)
	}
	gitCommand(t, "-C", root, "add", ".")
	gitCommand(t, "-C", root, "commit", "-qm", "workspace")
	repo := filepath.Join(root, "tuko-backoffice-old")
	gitCommand(t, "init", "-q", repo)
	gitCommand(t, "-C", repo, "remote", "add", "origin", "https://example.com/team/old.git")
	writeTestFile(t, filepath.Join(repo, "work.txt"), "unfinished work")
	configBefore := readTestFile(t, filepath.Join(root, "config.toml"))
	ignoreBefore := readTestFile(t, filepath.Join(root, ".gitignore"))
	// Paths remain relative to the workspace root even when invoked in docs/.
	for _, reference := range []string{"./tuko-backoffice-old", "tuko-backoffice-old/"} {
		excluded, err := ExcludeLocalRepository(filepath.Join(root, "docs"), reference, false)
		if err != nil || excluded != "tuko-backoffice-old" {
			t.Fatalf("exclude %q: %q, %v", reference, excluded, err)
		}
	}
	for _, recursive := range []bool{false, true} {
		if _, err := Init(context.Background(), root, InitOptions{Recursive: recursive, Describe: func(Repository) (string, error) { t.Fatal("excluded repository prompted"); return "", nil }}); err != nil {
			t.Fatal(err)
		}
	}
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := Update(context.Background(), root, UpdateOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 0 || !reflect.DeepEqual(config.LocalExcludedRepositories, []string{"tuko-backoffice-old"}) {
		t.Fatalf("config: %+v, %v", config, err)
	}
	if readTestFile(t, filepath.Join(root, "config.toml")) != configBefore || readTestFile(t, filepath.Join(root, ".gitignore")) != ignoreBefore {
		t.Fatal("local exclusion modified shared files")
	}
	if status := gitCommand(t, "-C", root, "status", "--porcelain"); status != "" {
		t.Fatalf("unregistered repo is not ignored locally: %s", status)
	}
	if strings.Contains(readTestFile(t, filepath.Join(root, "AGENTS.md")), "tuko-backoffice-old") {
		t.Fatal("excluded path added to agent index")
	}
	if readTestFile(t, filepath.Join(repo, "work.txt")) != "unfinished work" {
		t.Fatal("repository files changed")
	}
	// Removing the local rule makes an unregistered repository discoverable again.
	if _, err := ExcludeLocalRepository(root, "./tuko-backoffice-old", true); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(context.Background(), root, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Path != "tuko-backoffice-old" || len(config.LocalExcludedRepositories) != 0 {
		t.Fatalf("rediscovery: %+v, %v", config, err)
	}
}

func TestLocalExclusionBeforePathExistsSkipsGitInspection(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExcludeLocalRepository(root, "apps/old", false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "apps", "old"), 0755); err != nil {
		t.Fatal(err)
	}
	// Invalid Git metadata would fail inspection if init visited the excluded path.
	writeTestFile(t, filepath.Join(root, "apps", "old", ".git"), "not a git directory")
	gitCommand(t, "init", "-q", filepath.Join(root, "apps", "older"))
	if _, err := Init(context.Background(), root, InitOptions{Recursive: true}); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Path != "apps/older" {
		t.Fatalf("sibling discovery: %+v, %v", config, err)
	}
}

func TestUnregisteredLocalExclusionRejectsInvalidAndAmbiguousReferences(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Version: configVersion, Name: "workspace", Repositories: []Repository{{Name: "api", Path: "apps/api"}, {Name: "api", Path: "services/api"}}}
	if err := saveWorkspace(root, config); err != nil {
		t.Fatal(err)
	}
	if _, err := ExcludeLocalRepository(root, "existing-rule", false); err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, filepath.Join(root, localConfigFile))
	for _, reference := range []string{"", ".", "..", "../outside", "/outside", "apps/*", "apps\\repo", "apps\nrepo", "api"} {
		for _, remove := range []bool{false, true} {
			_, err := ExcludeLocalRepository(root, reference, remove)
			if err == nil {
				t.Errorf("accepted %q (remove=%v)", reference, remove)
			}
			if reference == "api" && err != nil && !strings.Contains(err.Error(), "ambiguous") {
				t.Errorf("lost ambiguity error: %v", err)
			}
		}
	}
	if got := readTestFile(t, filepath.Join(root, localConfigFile)); got != before {
		t.Fatal("invalid reference modified local config")
	}
	if _, err := ExcludeLocalRepository(root, "apps/api", false); err != nil {
		t.Fatal(err)
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.activeRepositories()) != 1 || config.activeRepositories()[0].Path != "services/api" {
		t.Fatalf("explicit path: %+v, %v", config, err)
	}
}
