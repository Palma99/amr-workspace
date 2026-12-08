package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"amr-workspace/internal/workspace"
)

func TestExcludeCommand(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	initTestRepositories(t, root, "backend", "frontend")
	t.Chdir(root)
	var out bytes.Buffer
	for _, args := range [][]string{
		{"init", "--exclude", "backend"},
		{"exclude", "frontend"},
		{"init"},
	} {
		if err := Run(context.Background(), args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 0 || len(config.ExcludedRepositories) != 2 {
		t.Fatalf("config: %+v, %v", config, err)
	}
	if err := Run(context.Background(), []string{"exclude", "--remove", "backend"}, &out); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), []string{"init"}, &out); err != nil {
		t.Fatal(err)
	}
	config, err = workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || config.Repositories[0].Name != "backend" {
		t.Fatalf("config: %+v, %v", config, err)
	}
}

func TestExcludeLocalUnregisteredRepositoryCommand(t *testing.T) {
	root, err := workspace.Create(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	initTestRepositories(t, root, "tuko-backoffice-old")
	t.Chdir(root)
	var out bytes.Buffer
	for _, args := range [][]string{{"exclude", "./tuko-backoffice-old", "--local"}, {"init", "--recursive"}} {
		if err := Run(context.Background(), args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	config, err := workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 0 || len(config.LocalExcludedRepositories) != 1 || config.LocalExcludedRepositories[0] != "tuko-backoffice-old" {
		t.Fatalf("local exclusion: %+v, %v", config, err)
	}
	for _, args := range [][]string{{"exclude", "tuko-backoffice-old", "--local", "--remove"}, {"init"}} {
		if err := Run(context.Background(), args, &out); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	config, err = workspace.LoadConfig(root)
	if err != nil || len(config.Repositories) != 1 || len(config.LocalExcludedRepositories) != 0 {
		t.Fatalf("rediscovery: %+v, %v", config, err)
	}
}
