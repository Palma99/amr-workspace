package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestCatalogCLI(t *testing.T) {
	root, err := workspace.Create(t.TempDir(), "team")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	run := func(args ...string) string {
		t.Helper()
		var output bytes.Buffer
		if err := Run(t.Context(), args, &output); err != nil {
			t.Fatalf("%v: %s %v", args, output.String(), err)
		}
		return output.String()
	}
	if got := run("list", "--json"); got != "[]\n" {
		t.Fatal(got)
	}
	if out, err := exec.Command("git", "init", "-q", "--initial-branch=main", "api").CombinedOutput(); err != nil {
		t.Fatal(string(out), err)
	}
	run("init")
	run("edit", "api", "--description", "Public API", "--url", "https://example.test/team/api.git")
	run("tag", "add", "api", "backend")
	got := run("list", "--json", "--tag", "backend")
	var entries []workspace.Entry
	if err := json.Unmarshal([]byte(got), &entries); err != nil || len(entries) != 1 || !entries[0].Local || entries[0].Description != "Public API" || strings.Contains(got, "example.test") {
		t.Fatalf("catalog: %s %v", got, err)
	}
	if got := run("status"); !strings.Contains(got, "main") || !strings.Contains(got, "clean") {
		t.Fatal(got)
	}
	if err := os.WriteFile("api/work.txt", []byte("keep me"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := run("status", "--json"); !strings.Contains(got, `"state":"dirty"`) {
		t.Fatal(got)
	}
	if got := run("doctor"); !strings.Contains(got, "passed") {
		t.Fatal(got)
	}
	run("exclude", "--local", "api")
	if got := run("list", "--json"); got != "[]\n" {
		t.Fatal(got)
	}
	if got := run("status", "--all"); !strings.Contains(got, "excluded") {
		t.Fatal(got)
	}
	run("exclude", "--local", "--remove", "api")
	run("docs", "add", "api.md", "--description", "Reference")
	run("docs", "remove", "docs/api.md")
	if _, err := os.Stat(filepath.Join("docs", "api.md")); err != nil {
		t.Fatal(err)
	}
	run("remove", "api")
	if got := run("list", "--json"); got != "[]\n" {
		t.Fatal(got)
	}
	if data, err := os.ReadFile("api/work.txt"); err != nil || string(data) != "keep me" {
		t.Fatal("remove changed files")
	}
	run("init")
	if got := run("list"); !strings.Contains(got, "api") {
		t.Fatal(got)
	}
	if err := os.Remove("AGENTS.md"); err != nil {
		t.Fatal(err)
	}
	if got := run("sync", "--dry-run", "--jobs", "2"); !strings.Contains(got, "would create or update AGENTS.md") {
		t.Fatal(got)
	}
	var output bytes.Buffer
	if err := Run(t.Context(), []string{"doctor"}, &output); err == nil || !strings.Contains(output.String(), "AGENTS.md") {
		t.Fatal(err, output.String())
	}
	if _, err := os.Stat("AGENTS.md"); !os.IsNotExist(err) {
		t.Fatal("inspection wrote files")
	}
	if err := Run(t.Context(), []string{"sync", "--jobs", "0"}, &output); err == nil {
		t.Fatal("accepted --jobs 0")
	}
}
