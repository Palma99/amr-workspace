package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncludeLinksCLI(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "fsbo")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(base, "workspaces/fsbo-backend")
	for _, args := range [][]string{{"init", "-q", source}, {"-C", source, "remote", "add", "origin", "git@example.test:org/api.git"}} {
		if output, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatal(err, string(output))
		}
	}
	t.Chdir(root)
	if err := os.Symlink("../workspaces/fsbo-backend", "backend"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", "broken"); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		var output bytes.Buffer
		command := newRootCommand()
		command.SetArgs(args)
		command.SetIn(strings.NewReader("API service\n"))
		command.SetOut(&output)
		command.SetErr(&output)
		if err := command.ExecuteContext(t.Context()); err != nil {
			t.Fatalf("%v: %s %v", args, output.String(), err)
		}
		return output.String()
	}
	got := run("init", "--include-links", "--with-descriptions")
	if !strings.Contains(got, "Skipped link broken") || !strings.Contains(got, "Description for backend") {
		t.Fatal(got)
	}
	got = run("list", "--json")
	if !strings.Contains(got, `"linked":true`) || !strings.Contains(got, `"local":false`) || !strings.Contains(got, "API service") || strings.Contains(got, "workspaces") {
		t.Fatal(got)
	}
	run("unbind", "backend")
	if _, err := os.Readlink("backend"); err != nil {
		t.Fatal(err)
	}
	run("bind", "backend", "../workspaces/fsbo-backend")
	if got := run("list"); !strings.Contains(got, "shared (link)") {
		t.Fatal(got)
	}
}
