package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentationCreatesNestedFileAndConditionalIndex(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	original := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if strings.Contains(original, "## Workspace documentation") || strings.Contains(original, "- `docs/`") {
		t.Fatal("empty workspace has documentation instructions")
	}
	document, err := AddDocumentation(context.Background(), filepath.Join(root, ".agents"), "architecture/service contracts.md", "API contracts and dependencies")
	if err != nil {
		t.Fatal(err)
	}
	if document.Path != "docs/architecture/service contracts.md" {
		t.Fatalf("path: %s", document.Path)
	}
	file := filepath.Join(root, filepath.FromSlash(document.Path))
	if info, err := os.Stat(file); err != nil || info.Size() != 0 {
		t.Fatalf("new file: %v, %v", info, err)
	}
	config, err := LoadConfig(root)
	if err != nil || len(config.Documentation) != 1 || config.Documentation[0] != document {
		t.Fatalf("configuration: %+v, %v", config, err)
	}
	index := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	for _, want := range []string{"## Workspace documentation", "Read only the relevant documents", "[docs/architecture/service contracts.md](docs/architecture/service%20contracts.md) — API contracts and dependencies"} {
		if !strings.Contains(index, want) {
			t.Fatalf("missing %q: %s", want, index)
		}
	}
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if next := readTestFile(t, filepath.Join(root, "AGENTS.md")); next != index {
		t.Fatal("sync changed documentation index")
	}
	if _, err := os.Stat(filepath.Join(root, localConfigFile)); !os.IsNotExist(err) {
		t.Fatal("shared documentation leaked into local config")
	}
	writeTestFile(t, file, "# Existing document\nDo not overwrite.\n")
	if _, err := AddDocumentation(context.Background(), root, "./docs/architecture/service contracts.md", "Updated description [with brackets]"); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, file); got != "# Existing document\nDo not overwrite.\n" {
		t.Fatal("existing document overwritten")
	}
	config, err = LoadConfig(root)
	if err != nil || len(config.Documentation) != 1 || config.Documentation[0].Description != "Updated description [with brackets]" {
		t.Fatalf("updated metadata: %+v, %v", config, err)
	}
	if !strings.Contains(readTestFile(t, filepath.Join(root, "AGENTS.md")), `Updated description \[with brackets\]`) {
		t.Fatal("description was not escaped")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	index = readTestFile(t, filepath.Join(root, "AGENTS.md"))
	if strings.Contains(index, "## Workspace documentation") || strings.Contains(index, "- `docs/`") {
		t.Fatal("missing documentation still listed")
	}
	// Config remains the source of truth; an unregistered file must not add instructions.
	writeTestFile(t, filepath.Join(root, "docs", "unregistered.md"), "not indexed")
	if err := Sync(context.Background(), root, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(readTestFile(t, filepath.Join(root, "AGENTS.md")), "## Workspace documentation") {
		t.Fatal("unregistered document listed")
	}
}

func TestDocumentationRejectsInvalidInputsWithoutWrites(t *testing.T) {
	root, err := Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	configBefore := readTestFile(t, filepath.Join(root, "config.toml"))
	indexBefore := readTestFile(t, filepath.Join(root, "AGENTS.md"))
	for _, reference := range []string{"", ".", "docs", "docs/", "../escape.md", "docs/../escape.md", "./docs/../escape.md", "/absolute.md", "nested/../../escape.md", "a\\b.md", "a\nb.md"} {
		if _, err := AddDocumentation(context.Background(), root, reference, "description"); err == nil {
			t.Errorf("accepted %q", reference)
		}
	}
	if _, err := AddDocumentation(context.Background(), root, "nested/file.md", "  "); err == nil {
		t.Fatal("empty description accepted")
	}
	if got := readTestFile(t, filepath.Join(root, "config.toml")); got != configBefore {
		t.Fatal("invalid input changed config")
	}
	if got := readTestFile(t, filepath.Join(root, "AGENTS.md")); got != indexBefore {
		t.Fatal("invalid input changed index")
	}
	entries, err := os.ReadDir(filepath.Join(root, "docs"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("files left behind: %v, %v", entries, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AddDocumentation(ctx, root, "nested/file.md", "description"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestDocumentationPreservesFilesAndRollsBackOnMetadataFailure(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existing], func(t *testing.T) {
			root, err := Create(t.TempDir(), "workspace")
			if err != nil {
				t.Fatal(err)
			}
			reference := "nested/file.md"
			if existing {
				reference = "file.md"
				writeTestFile(t, filepath.Join(root, "docs", reference), "keep")
			}
			before := readTestFile(t, filepath.Join(root, "config.toml"))
			if err := os.Mkdir(filepath.Join(root, customAgentsFile), 0755); err != nil {
				t.Fatal(err)
			}
			if _, err := AddDocumentation(context.Background(), root, reference, "description"); err == nil {
				t.Fatal("expected metadata failure")
			}
			if got := readTestFile(t, filepath.Join(root, "config.toml")); got != before {
				t.Fatal("config changed on failure")
			}
			if existing {
				if got := readTestFile(t, filepath.Join(root, "docs", reference)); got != "keep" {
					t.Fatal("existing file changed")
				}
			} else {
				if _, err := os.Stat(filepath.Join(root, "docs", "nested")); !os.IsNotExist(err) {
					t.Fatal("failed registration left directories")
				}
			}
		})
	}
}

func TestDocumentationRejectsDirectoriesAndSymlinks(t *testing.T) {
	for _, scenario := range []string{"file symlink", "parent symlink", "docs symlink", "directory"} {
		t.Run(scenario, func(t *testing.T) {
			root, err := Create(t.TempDir(), "workspace")
			if err != nil {
				t.Fatal(err)
			}
			external := t.TempDir()
			writeTestFile(t, filepath.Join(external, "file.md"), "outside")
			reference := "file.md"
			switch scenario {
			case "file symlink":
				err = os.Symlink(filepath.Join(external, "file.md"), filepath.Join(root, "docs", "file.md"))
			case "parent symlink":
				err = os.Symlink(external, filepath.Join(root, "docs", "nested"))
				reference = "nested/file.md"
			case "docs symlink":
				if err = os.Remove(filepath.Join(root, "docs")); err == nil {
					err = os.Symlink(external, filepath.Join(root, "docs"))
				}
			case "directory":
				err = os.Mkdir(filepath.Join(root, "docs", "file.md"), 0755)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := AddDocumentation(context.Background(), root, reference, "description"); err == nil {
				t.Fatal("unsupported document accepted")
			}
			if readTestFile(t, filepath.Join(external, "file.md")) != "outside" {
				t.Fatal("external file changed")
			}
		})
	}
}

func TestDocumentationSharedAcrossCloneAndPreservedByClean(t *testing.T) {
	teamGit(t)
	source, err := CreateWith(t.TempDir(), "workspace", CreateOptions{Git: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddDocumentation(context.Background(), source, "guide.md", "Team guide"); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(source, "docs", "guide.md"), "guide content")
	gitCommand(t, "-C", source, "add", ".")
	gitCommand(t, "-C", source, "commit", "-qm", "documentation")
	root, err := Clone(context.Background(), t.TempDir(), source, "copy", CloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readTestFile(t, filepath.Join(root, "AGENTS.md")), "[docs/guide.md](docs/guide.md) — Team guide") {
		t.Fatal("clone omitted documentation")
	}
	if status := gitCommand(t, "-C", root, "status", "--porcelain"); status != "" {
		t.Fatalf("clone changed shared files: %s", status)
	}
	if err := Clean(context.Background(), root, CleanOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := readTestFile(t, filepath.Join(root, "docs", "guide.md")); got != "guide content" {
		t.Fatal("clean removed documentation")
	}
}

func TestDocumentationConfigValidation(t *testing.T) {
	for _, documents := range [][]Document{
		{{Path: "../outside", Description: "Bad path"}},
		{{Path: "docs/file.md", Description: ""}},
		{{Path: "docs/file.md", Description: "One"}, {Path: "docs/file.md", Description: "Duplicate"}},
	} {
		config := Config{Version: configVersion, Name: "workspace", Documentation: documents}
		if err := config.validate(); err == nil {
			t.Fatalf("invalid documentation accepted: %+v", documents)
		}
	}
}
