package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	parent := t.TempDir()
	for _, name := range []string{"first-workspace", "second.workspace"} {
		root, err := Create(parent, name)
		if err != nil {
			t.Fatal(err)
		}
		config, err := LoadConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		if config.Version != 1 || config.Name != name || len(config.Repositories) != 0 {
			t.Fatalf("unexpected config: %+v", config)
		}
	}
}

func TestLoadLegacyConfig(t *testing.T) {
	root := t.TempDir()
	// The exact layout written by the original implementation.
	if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte("version = 1\nname = \"legacy\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	config, err := LoadConfig(root)
	if err != nil || config.Name != "legacy" || config.Version != 1 || len(config.Repositories) != 0 {
		t.Fatalf("legacy config = %+v, error = %v", config, err)
	}
}

func TestInvalidConfigPreventsAdd(t *testing.T) {
	for name, content := range map[string]string{
		"syntax":            "name = [",
		"missing version":   "name = \"demo\"\n",
		"future version":    "version = 2\nname = \"demo\"\n",
		"missing name":      "version = 1\n",
		"invalid name":      "version = 1\nname = \"../escape\"\n",
		"wrong value type":  "version = []\nname = \"demo\"\n",
		"outside workspace": "version = 1\nname = \"demo\"\n[[repositories]]\nname = \"repo\"\npath = \"../outside\"\n",
		"duplicate paths":   "version = 1\nname = \"demo\"\n[[repositories]]\nname = \"one\"\npath = \"repo\"\n[[repositories]]\nname = \"two\"\npath = \"repo/\"\n",
		"missing repo name": "version = 1\nname = \"demo\"\n[[repositories]]\npath = \"repo\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			root, err := Create(t.TempDir(), "demo")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := Find(filepath.Join(root, "docs")); err == nil {
				t.Fatal("Find accepted an invalid workspace config")
			}
			if _, err := Add(context.Background(), root, "https://example.com/repo.git", AddOptions{}); err == nil {
				t.Fatal("Add accepted an invalid workspace config")
			}
			entries, err := os.ReadDir(filepath.Join(root, "repositories"))
			if err != nil || len(entries) != 0 {
				t.Fatalf("Add modified the workspace: %v, %v", entries, err)
			}
		})
	}
}
