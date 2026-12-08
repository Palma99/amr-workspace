package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"amr-workspace/internal/buildinfo"
)

func TestVersionAndUpgradeOutsideWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	previous := buildinfo.Version
	buildinfo.Version = "v1.2.3"
	t.Cleanup(func() { buildinfo.Version = previous })
	var out bytes.Buffer
	if err := Run(context.Background(), []string{"--version"}, &out); err != nil || out.String() != "amw v1.2.3\n" {
		t.Fatalf("version: %v: %s", err, &out)
	}
	out.Reset()
	if err := Run(context.Background(), []string{"upgrade", "--help"}, &out); err != nil || !strings.Contains(out.String(), "--check") {
		t.Fatalf("help: %v: %s", err, &out)
	}
	out.Reset()
	if err := Run(context.Background(), []string{"upgrade", "--check", "--repo", "invalid"}, &out); err == nil || !strings.Contains(err.Error(), "release repository") {
		t.Fatalf("repository validation: %v", err)
	}
}
