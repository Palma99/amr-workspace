package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// teamGit isolates Git from the user's configuration and maps the team's
// remote URLs to local bare repositories, as a real SSH remote would be.
func teamGit(t *testing.T) (remotes string) {
	t.Helper()
	dir := t.TempDir()
	remotes = filepath.Join(dir, "remotes")
	if err := os.Mkdir(remotes, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(name, "Test")
	}
	for _, name := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(name, "test@example.com")
	}
	gitCommand(t, "config", "--global", "url."+remotes+"/.insteadOf", "git@example.com:team/")
	gitCommand(t, "config", "--global", "init.defaultBranch", "main")
	return remotes
}

// publish creates a team remote with one commit.
func publish(t *testing.T, remotes, name string) {
	t.Helper()
	gitCommand(t, "init", "-q", "--bare", filepath.Join(remotes, name+".git"))
	seed := filepath.Join(t.TempDir(), name)
	gitCommand(t, "clone", "-q", "git@example.com:team/"+name+".git", seed)
	writeTestFile(t, filepath.Join(seed, "README"), name)
	gitCommand(t, "-C", seed, "add", ".")
	gitCommand(t, "-C", seed, "commit", "-qm", "init")
	gitCommand(t, "-C", seed, "push", "-q", "origin", "main")
}

func TestIsPortableRemote(t *testing.T) {
	for remote, want := range map[string]bool{
		"git@github.com:team/api.git": true,
		"github.com:team/api.git":     true,
		"https://github.com/team/api": true,
		"ssh://git@host/team/api.git": true,
		"file:///srv/git/api.git":     false,
		"/srv/git/api.git":            false,
		"../api.git":                  false,
		"api.git":                     false,
		"./dir:with-colon/api.git":    false,
		"dir/with:colon":              false,
		"":                            false,
	} {
		if got := isPortableRemote(remote); got != want {
			t.Errorf("isPortableRemote(%q) = %v, want %v", remote, got, want)
		}
	}
}

func TestGitignorePatterns(t *testing.T) {
	config := Config{Repositories: []Repository{
		{Name: "api", Path: "api"},
		{Name: "odd", Path: "apps/a*b?[c] "},
		{Name: "cloned", Path: "repositories/cloned"},
		{Name: "mine", Path: "scratch", Local: true},
	}}
	want := []string{"/config.local.toml", "/AGENTS.md", "/repositories/", "/api/", `/apps/a\*b\?\[c]\ /`}
	if got := gitignorePatterns(config); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("patterns = %q, want %q", got, want)
	}
	if got := repositoryPatterns(config.Repositories, true); len(got) != 1 || got[0] != "/scratch/" {
		t.Fatalf("local patterns = %q", got)
	}
}

func TestTeamWorkflow(t *testing.T) {
	remotes := teamGit(t)
	publish(t, remotes, "api")
	publish(t, remotes, "web")
	gitCommand(t, "init", "-q", "--bare", filepath.Join(remotes, "platform.git"))

	// The lead initializes an existing folder where repositories live at the root.
	lead := filepath.Join(t.TempDir(), "platform")
	gitCommand(t, "clone", "-q", "git@example.com:team/api.git", filepath.Join(lead, "api"))
	gitCommand(t, "clone", "-q", "git@example.com:team/web.git", filepath.Join(lead, "apps", "web"))
	gitCommand(t, "init", "-q", filepath.Join(lead, "scratch")) // Personal, no remote.
	gitCommand(t, "init", "-q", lead)
	if _, err := Init(context.Background(), lead, InitOptions{Recursive: true, Integrations: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := TagRepository(lead, "api", TagChange{Add: []string{"backend"}}); err != nil {
		t.Fatal(err)
	}
	shared := readTestFile(t, filepath.Join(lead, "config.toml"))
	if !strings.Contains(shared, "git@example.com:team/api.git") || strings.Contains(shared, "scratch") {
		t.Fatalf("shared config: %s", shared)
	}
	if !strings.Contains(readTestFile(t, filepath.Join(lead, ".git", "info", "exclude")), "/scratch/") {
		t.Fatal("local repository not excluded for this clone")
	}
	if index := readTestFile(t, filepath.Join(lead, "AGENTS.md")); !strings.Contains(index, "[scratch](scratch/)") {
		t.Fatalf("local index omits a personal repository: %s", index)
	}
	gitCommand(t, "-C", lead, "add", ".")
	staged := gitCommand(t, "-C", lead, "diff", "--cached", "--name-only")
	if staged != ".gitignore\nCLAUDE.md\nREADME.md\nconfig.toml" {
		t.Fatalf("staged files = %q", staged)
	}
	gitCommand(t, "-C", lead, "commit", "-qm", "workspace")
	gitCommand(t, "-C", lead, "push", "-q", "git@example.com:team/platform.git", "main")

	// A new member clones only the backend area first.
	var cloned []string
	newcomer, err := Clone(context.Background(), t.TempDir(), "git@example.com:team/platform.git", "", CloneOptions{SyncOptions: SyncOptions{
		Tags: []string{"backend"},
		Report: func(result SyncResult) error {
			cloned = append(cloned, result.Repository.Name+":"+string(result.Status))
			return nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(newcomer) != "platform" || strings.Join(cloned, ",") != "api:cloned" {
		t.Fatalf("clone = %s, %v", newcomer, cloned)
	}
	for _, path := range []string{"api/README", "CLAUDE.md", ".agents", "docs"} {
		if _, err := os.Stat(filepath.Join(newcomer, path)); err != nil {
			t.Errorf("missing %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(newcomer, "scratch")); !os.IsNotExist(err) {
		t.Fatal("local repository of the lead was cloned")
	}
	// Then everything else; a personal link must not change shared files.
	if err := Sync(context.Background(), newcomer, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(newcomer, "apps", "web", "README")); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(t.TempDir(), "mine")
	gitCommand(t, "init", "-q", mine)
	if _, err := Add(context.Background(), newcomer, mine, AddOptions{Link: true}); err != nil {
		t.Fatal(err)
	}
	if status := gitCommand(t, "-C", newcomer, "status", "--porcelain"); status != "" {
		t.Fatalf("newcomer's workspace is not clean: %q", status)
	}
	if !strings.Contains(readTestFile(t, filepath.Join(newcomer, "AGENTS.md")), "[mine](repositories/mine/)") {
		t.Fatal("local link missing from AGENTS.md")
	}
	// Removing the link and syncing re-creates it from config.local.toml.
	if err := os.Remove(filepath.Join(newcomer, "repositories", "mine")); err != nil {
		t.Fatal(err)
	}
	var statuses []string
	if err := Sync(context.Background(), newcomer, SyncOptions{Report: func(result SyncResult) error {
		statuses = append(statuses, result.Repository.Name+":"+string(result.Status))
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(statuses, ",") != "api:present,web:present,mine:linked" {
		t.Fatalf("statuses = %v", statuses)
	}
}

func TestSyncKeepsHandWrittenConfigAndSkipsMissingURL(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	config := "# Team workspace: edit by hand if needed.\nversion = 1\nname = \"workspace\"\n\n[[repositories]]\nname = \"orphan\"\npath = \"orphan\"\ndescription = \"\"\n"
	writeTestFile(t, filepath.Join(root, "config.toml"), config)
	var results []SyncResult
	if err := Sync(context.Background(), root, SyncOptions{Report: func(result SyncResult) error {
		results = append(results, result)
		return nil
	}}); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != SyncSkipped {
		t.Fatalf("results = %+v", results)
	}
	if got := readTestFile(t, filepath.Join(root, "config.toml")); got != config {
		t.Fatalf("unchanged config was rewritten:\n%s", got)
	}
}

func TestLegacyLinkMovesToLocalConfig(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	config := "version = 1\nname = 'workspace'\n[[repositories]]\nname = 'linked'\npath = 'repositories/linked'\ntype = 'symlink'\ntarget = '" + target + "'\n"
	writeTestFile(t, filepath.Join(root, "config.toml"), config)
	if _, err := TagRepository(root, "linked", TagChange{Add: []string{"mine"}}); err != nil {
		t.Fatal(err)
	}
	if shared := readTestFile(t, filepath.Join(root, "config.toml")); strings.Contains(shared, "linked") {
		t.Fatalf("link still in shared config: %s", shared)
	}
	if local := readTestFile(t, filepath.Join(root, localConfigFile)); !strings.Contains(local, target) || !strings.Contains(local, "mine") {
		t.Fatalf("local config: %s", local)
	}
	loaded, err := LoadConfig(root)
	if err != nil || len(loaded.Repositories) != 1 || !loaded.Repositories[0].Local {
		t.Fatalf("config = %+v, %v", loaded, err)
	}
	// Duplicates across the two files are rejected.
	writeTestFile(t, filepath.Join(root, "config.toml"), "version = 1\nname = 'workspace'\n[[repositories]]\nname = 'x'\npath = 'repositories/linked'\n")
	if _, err := LoadConfig(root); err == nil {
		t.Fatal("duplicate path across config files must be rejected")
	}
}

func TestCloneRejectsNonWorkspace(t *testing.T) {
	remotes := teamGit(t)
	publish(t, remotes, "plain")
	parent := t.TempDir()
	if _, err := Clone(context.Background(), parent, "git@example.com:team/plain.git", "", CloneOptions{}); err == nil || !strings.Contains(err.Error(), "not an amr-workspace") {
		t.Fatalf("Clone error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(parent, "plain")); !os.IsNotExist(err) {
		t.Fatal("rejected clone left files behind")
	}
	if err := os.Mkdir(filepath.Join(parent, "taken"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Clone(context.Background(), parent, "git@example.com:team/plain.git", "taken", CloneOptions{}); err == nil {
		t.Fatal("existing destination must be rejected")
	}
}
