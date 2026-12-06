package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// checkAgentsIntegration accepts both outcomes for AGENTS.md: a link on
// case-sensitive file systems, agents.md itself on case-insensitive ones.
func checkAgentsIntegration(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, "AGENTS.md")
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("AGENTS.md missing: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if target, err := os.Readlink(path); err != nil || target != "agents.md" {
			t.Fatalf("AGENTS.md link = %q, %v", target, err)
		}
		return
	}
	if same, err := sameAsIndex(root, path); err != nil || !same {
		t.Fatalf("AGENTS.md is a separate file: %v", err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateWithIntegrations(t *testing.T) {
	var results []IntegrationResult
	root, err := CreateWith(t.TempDir(), "demo", CreateOptions{
		Integrations: []string{"Claude", "agents", "claude"},
		ReportIntegration: func(result IntegrationResult) error {
			results = append(results, result)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	checkAgentsIntegration(t, root)
	if got := readFile(t, filepath.Join(root, "CLAUDE.md")); got != integrationStart+"\n@agents.md\n"+integrationEnd+"\n" {
		t.Fatalf("CLAUDE.md = %q", got)
	}
	config, err := LoadConfig(root)
	if err != nil || strings.Join(config.Integrations, ",") != "agents,claude" {
		t.Fatalf("integrations = %v, %v", config.Integrations, err)
	}
	if _, err := CreateWith(t.TempDir(), "bad", CreateOptions{Integrations: []string{"unknown"}}); err == nil {
		t.Fatal("unknown integration must be rejected")
	}
}

func TestIntegratePreservesUserInstructions(t *testing.T) {
	root, err := Create(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	claude := filepath.Join(root, "CLAUDE.md")
	custom := "# Team rules\n\nAlways run the linters.\n"
	if err := os.WriteFile(claude, []byte(custom), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := Integrate(ctx, root, IntegrateOptions{Enable: []string{"claude", "gemini"}}, nil); err != nil {
		t.Fatal(err)
	}
	want := custom + "\n" + integrationStart + "\n@agents.md\n" + integrationEnd + "\n"
	if got := readFile(t, claude); got != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	if info, err := os.Stat(claude); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("CLAUDE.md mode changed: %v, %v", info, err)
	}
	// Running again is idempotent and re-creates deleted files of enabled tools.
	if err := os.Remove(filepath.Join(root, "GEMINI.md")); err != nil {
		t.Fatal(err)
	}
	var actions []string
	if err := Integrate(ctx, root, IntegrateOptions{}, func(result IntegrationResult) error {
		actions = append(actions, result.Name+":"+string(result.Action))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(actions, ",") != "claude:unchanged,gemini:created" {
		t.Fatalf("actions = %v", actions)
	}
	if err := Integrate(ctx, root, IntegrateOptions{Disable: []string{"claude", "gemini"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, claude); got != custom {
		t.Fatalf("CLAUDE.md after removal = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(root, "GEMINI.md")); !os.IsNotExist(err) {
		t.Fatalf("GEMINI.md should be removed: %v", err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Integrations) != 0 {
		t.Fatalf("integrations = %v, %v", config.Integrations, err)
	}
}

func TestIntegrateRejectsConflictsWithoutChanges(t *testing.T) {
	root, err := Create(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	configBefore := readFile(t, filepath.Join(root, "config.toml"))
	broken := "rules\n" + integrationStart + "\n"
	if err := os.WriteFile(filepath.Join(root, "GEMINI.md"), []byte(broken), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("elsewhere.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, options := range []IntegrateOptions{
		{Enable: []string{"gemini"}},
		{Enable: []string{"claude"}},
		{Enable: []string{"nope"}},
		{Enable: []string{"claude"}, Disable: []string{"claude"}},
	} {
		if err := Integrate(ctx, root, options, nil); err == nil {
			t.Errorf("Integrate(%+v) should fail", options)
		}
	}
	if readFile(t, filepath.Join(root, "config.toml")) != configBefore || readFile(t, filepath.Join(root, "GEMINI.md")) != broken {
		t.Fatal("failed integration modified workspace files")
	}
}

func TestCleanRemovesIntegrations(t *testing.T) {
	root, err := CreateWith(t.TempDir(), "demo", CreateOptions{Integrations: []string{"agents", "claude", "gemini"}})
	if err != nil {
		t.Fatal(err)
	}
	custom := "# Gemini rules\n"
	gemini := filepath.Join(root, "GEMINI.md")
	if err := os.WriteFile(gemini, []byte(custom+"\n"+readFile(t, gemini)), 0644); err != nil {
		t.Fatal(err)
	}
	var paths []string
	if err := Clean(context.Background(), root, CleanOptions{}, func(result CleanResult) error {
		paths = append(paths, result.Path+":"+string(result.Action))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	report := strings.Join(paths, ",")
	if !strings.Contains(report, "CLAUDE.md:remove") || !strings.Contains(report, "GEMINI.md:update") {
		t.Fatalf("report = %s", report)
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md", "agents.md", "config.toml"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("%s should be removed: %v", name, err)
		}
	}
	if got := readFile(t, gemini); got != custom {
		t.Fatalf("GEMINI.md = %q", got)
	}
}

func TestBlockEditing(t *testing.T) {
	managed := integrationStart + "\nx\n" + integrationEnd
	for _, test := range []struct{ before, after string }{
		{"", managed + "\n"},
		{"a\n", "a\n\n" + managed + "\n"},
		{"a", "a\n\n" + managed + "\n"},
		{"a\n\n" + integrationStart + "\nold\n" + integrationEnd + "\n\nb\n", "a\n\n" + managed + "\n\nb\n"},
	} {
		got, err := upsertBlock(test.before, managed, "F.md")
		if err != nil || got != test.after {
			t.Errorf("upsertBlock(%q) = %q, %v; want %q", test.before, got, err, test.after)
		}
	}
	if got, found, err := removeBlock("a\n\n"+managed+"\n\nb\n", "F.md"); err != nil || !found || got != "a\n\nb\n" {
		t.Errorf("removeBlock = %q, %v, %v", got, found, err)
	}
	if _, err := upsertBlock(integrationEnd+"\n"+integrationStart, managed, "F.md"); err == nil {
		t.Error("reversed markers must be rejected")
	}
}
