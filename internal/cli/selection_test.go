package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestCloneSelectionCommand(t *testing.T) {
	parent := t.TempDir()
	source, err := workspace.CreateWith(parent, "team", workspace.CreateOptions{Git: true})
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately unreachable: exclusion must prevent Git from trying the remote.
	config := "version = 1\nname = 'team'\n[[repositories]]\nname = 'api'\npath = 'platform/api'\nurl = 'https://invalid.invalid/api.git'\n"
	if err := os.WriteFile(filepath.Join(source, "config.toml"), []byte(config), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "."}, {"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null", "commit", "--no-gpg-sign", "-qm", "workspace"}} {
		if output, err := exec.Command("git", append([]string{"-C", source}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git: %v: %s", err, output)
		}
	}
	t.Chdir(parent)
	for _, scenario := range []string{"interactive", "explicit", "eof"} {
		t.Run(scenario, func(t *testing.T) {
			dest := filepath.Join(parent, scenario)
			args := []string{"clone", source, dest}
			input := ""
			if scenario == "explicit" {
				args = append(args, "--exclude", "api")
			} else {
				args = append(args, "--interactive")
				if scenario == "interactive" {
					input = "n\n99\n1\n"
				}
			}
			command := newRootCommand()
			var out bytes.Buffer
			command.SetOut(&out)
			command.SetErr(&out)
			command.SetIn(strings.NewReader(input))
			command.SetArgs(args)
			err := command.ExecuteContext(context.Background())
			if scenario == "eof" {
				if err == nil || !strings.Contains(err.Error(), "selection") {
					t.Fatalf("EOF: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("clone: %v: %s", err, &out)
			}
			loaded, err := workspace.LoadConfig(dest)
			if err != nil || len(loaded.Repositories) != 1 || len(loaded.LocalExcludedRepositories) != 1 {
				t.Fatalf("selection: %+v, %v", loaded, err)
			}
			if scenario == "interactive" && (!strings.Contains(out.String(), "invalid repository number") || !strings.Contains(out.String(), "Selected 0 of 1")) {
				t.Fatalf("prompt: %s", &out)
			}
			t.Chdir(dest)
			for _, args := range [][]string{{"sync"}, {"update"}, {"exclude", "api", "--local", "--remove"}} {
				if err := Run(context.Background(), args, &out); err != nil {
					t.Fatalf("%v: %v", args, err)
				}
			}
			loaded, err = workspace.LoadConfig(dest)
			if err != nil || len(loaded.LocalExcludedRepositories) != 0 {
				t.Fatalf("remove: %+v, %v", loaded, err)
			}
			t.Chdir(parent)
		})
	}
}

func TestCloneSelectionFlagConflicts(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, flags := range [][]string{{"--all", "--interactive"}, {"--all", "--exclude", "api"}, {"--interactive", "--exclude", "api"}, {"--interactive", "--tag", "web"}} {
		var out bytes.Buffer
		args := append([]string{"clone", "unreachable"}, flags...)
		if err := Run(context.Background(), args, &out); err == nil {
			t.Fatalf("accepted %v", flags)
		}
		if out.Len() != 0 {
			t.Fatalf("side effects before validation: %s", &out)
		}
	}
}

func TestRepositorySelectorIncludesAllByDefault(t *testing.T) {
	command := newCloneCommand()
	command.SetContext(context.Background())
	command.SetIn(strings.NewReader("\n"))
	var out bytes.Buffer
	command.SetOut(&out)
	excluded, err := repositorySelector(command)([]workspace.Repository{{Name: "api", Path: "api"}})
	if err != nil || len(excluded) != 0 {
		t.Fatalf("default selection: %v, %v", excluded, err)
	}
}
