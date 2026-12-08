package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"amr-workspace/internal/workspace"
)

func runInitWithInput(ctx context.Context, args []string, input io.Reader, out io.Writer) error {
	root := newRootCommand()
	root.SetArgs(args)
	root.SetIn(input)
	root.SetOut(out)
	root.SetErr(out)
	return root.ExecuteContext(ctx)
}

func initTestRepositories(t *testing.T, root string, paths ...string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, path := range paths {
		if output, err := exec.Command("git", "init", "-q", filepath.Join(root, path)).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v: %s", err, output)
		}
	}
}

func TestInitWithDescriptions(t *testing.T) {
	root := t.TempDir()
	initTestRepositories(t, root, "api", "apps/worker", "web")
	args := []string{"init", root, "--with-descriptions", "--recursive"}
	var out bytes.Buffer
	// An empty CRLF line uses the placeholder; the final response need not end in a newline.
	if err := runInitWithInput(context.Background(), args, strings.NewReader("  API di gestione  \n\r\nInterfaccia web"), &out); err != nil {
		t.Fatal(err)
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 3 {
		t.Fatalf("config: %+v, %v", config, err)
	}
	want := map[string]string{"api": "API di gestione", "apps/worker": "", "web": "Interfaccia web"}
	for _, repo := range config.Repositories {
		if repo.Description != want[repo.Path] {
			t.Errorf("%s description = %q, want %q", repo.Path, repo.Description, want[repo.Path])
		}
		if !strings.Contains(out.String(), "("+repo.Path+") [Enter for placeholder]") {
			t.Errorf("missing prompt for %s: %s", repo.Path, &out)
		}
	}
	// Repositories without a remote are local: they are indexed in the generated AGENTS.md.
	index, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil || !strings.Contains(string(index), "[worker](apps/worker/) — Description not set.") || !strings.Contains(string(index), "[api](api/) — API di gestione") {
		t.Fatalf("index: %s, %v", index, err)
	}
	// Without the flag, descriptions must be preserved and no input is requested.
	out.Reset()
	if err := runInitWithInput(context.Background(), []string{"init", root, "--recursive"}, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "Description for") {
		t.Fatal("init prompted without --with-descriptions")
	}
	config, err = workspace.LoadConfig(root)
	if err != nil || config.Repositories[0].Description != "API di gestione" {
		t.Fatalf("noninteractive init changed descriptions: %+v, %v", config, err)
	}
	// With the flag, a blank response explicitly selects the placeholder even for an existing description.
	out.Reset()
	if err := runInitWithInput(context.Background(), args, strings.NewReader("\nWorker jobs\nWeb UI\n"), &out); err != nil {
		t.Fatal(err)
	}
	config, err = workspace.LoadConfig(root)
	if err != nil || config.Repositories[0].Description != "" || config.Repositories[1].Description != "Worker jobs" {
		t.Fatalf("description refresh: %+v, %v", config, err)
	}
	if !strings.Contains(out.String(), "Current description for api: API di gestione") {
		t.Fatal("existing description was not shown")
	}
}

func TestInitIncompleteDescriptionsDoNotWrite(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existing], func(t *testing.T) {
			root := t.TempDir()
			initTestRepositories(t, root, "api", "web")
			before := make(map[string]string)
			if existing {
				if _, err := workspace.Init(context.Background(), root, workspace.InitOptions{}); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"config.toml", "AGENTS.md"} {
					data, err := os.ReadFile(filepath.Join(root, name))
					if err != nil {
						t.Fatal(err)
					}
					before[name] = string(data)
				}
			}
			var out bytes.Buffer
			err := runInitWithInput(context.Background(), []string{"init", root, "--with-descriptions"}, strings.NewReader("First description\n"), &out)
			if !errors.Is(err, io.EOF) {
				t.Fatalf("expected incomplete input error, got %v", err)
			}
			for _, name := range []string{"config.toml", "AGENTS.md"} {
				data, err := os.ReadFile(filepath.Join(root, name))
				if existing {
					if err != nil || string(data) != before[name] {
						t.Fatalf("partial input changed %s: %v", name, err)
					}
				} else if !os.IsNotExist(err) {
					t.Fatalf("partial input created %s: %v", name, err)
				}
			}
		})
	}
}

func TestReadDescriptionCancellation(t *testing.T) {
	input, output := io.Pipe()
	defer input.Close()
	defer output.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readDescription(ctx, bufio.NewReader(input)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error = %v", err)
	}
}
