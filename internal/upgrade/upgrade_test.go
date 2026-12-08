package upgrade

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func archiveFixture(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var output bytes.Buffer
	compressed := gzip.NewWriter(&output)
	archive := tar.NewWriter(compressed)
	for name, body := range entries {
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

type upgradeFixture struct {
	mu                        sync.Mutex
	updater                   updater
	executable, asset, binary string
	archive                   []byte
	manifest                  string
	latest                    release
	requests                  []string
	status                    int
	beforeArchive             func()
}

func newFixture(t *testing.T) *upgradeFixture {
	t.Helper()
	fixture := &upgradeFixture{
		executable: filepath.Join(t.TempDir(), "amw"),
		asset:      "amr-workspace_v1.2.3_linux_amd64.tar.gz",
		binary:     "#!/bin/sh\nprintf 'amw v1.2.3\\n'\n",
	}
	fixture.archive = archiveFixture(t, map[string]string{"amw": fixture.binary})
	checksum := sha256.Sum256(fixture.archive)
	fixture.manifest = hex.EncodeToString(checksum[:]) + "  " + fixture.asset + "\n"
	fixture.latest.Tag = "v1.2.3"
	fixture.latest.Assets = []struct {
		Name string `json:"name"`
	}{{Name: fixture.asset}, {Name: "checksums.txt"}}
	if err := os.WriteFile(fixture.executable, []byte("old executable"), 0751); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.mu.Lock()
		fixture.requests = append(fixture.requests, r.URL.Path)
		fixture.mu.Unlock()
		if fixture.status != 0 {
			w.WriteHeader(fixture.status)
			return
		}
		switch r.URL.Path {
		case "/repos/example/amw/releases/latest":
			if r.Header.Get("User-Agent") == "" {
				t.Error("missing user agent")
			}
			if err := json.NewEncoder(w).Encode(fixture.latest); err != nil {
				t.Error(err)
			}
		case "/example/amw/releases/download/v1.2.3/checksums.txt":
			fmt.Fprint(w, fixture.manifest)
		case "/example/amw/releases/download/v1.2.3/" + fixture.asset:
			if fixture.beforeArchive != nil {
				fixture.beforeArchive()
			}
			w.Write(fixture.archive)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	fixture.updater = updater{client: server.Client(), apiBase: server.URL, downloadBase: server.URL, platform: "linux", architecture: "amd64", executable: func() (string, error) { return fixture.executable, nil }}
	return fixture
}

func (f *upgradeFixture) requestPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

func TestUpgradeReplacesOnlyTheExecutableAfterVerification(t *testing.T) {
	f := newFixture(t)
	result, err := f.updater.run(context.Background(), Options{Repository: "example/amw", CurrentVersion: "v1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Available || !result.Updated || result.LatestVersion != "v1.2.3" || result.Path != f.executable {
		t.Fatalf("result: %+v", result)
	}
	data, err := os.ReadFile(f.executable)
	if err != nil || string(data) != f.binary {
		t.Fatalf("binary: %q, %v", data, err)
	}
	info, err := os.Stat(f.executable)
	if err != nil || info.Mode().Perm() != 0751 {
		t.Fatalf("permissions: %v, %v", info, err)
	}
	entries, err := os.ReadDir(filepath.Dir(f.executable))
	if err != nil || len(entries) != 1 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
}

func TestUpgradeCheckDoesNotDownloadOrResolveExecutable(t *testing.T) {
	f := newFixture(t)
	f.updater.executable = func() (string, error) { t.Fatal("check resolved executable"); return "", nil }
	result, err := f.updater.run(context.Background(), Options{Repository: "example/amw", CurrentVersion: "v1.0.0", CheckOnly: true})
	if err != nil || !result.Available || result.Updated {
		t.Fatalf("check: %+v, %v", result, err)
	}
	if len(f.requestPaths()) != 1 {
		t.Fatalf("check downloaded assets: %v", f.requestPaths())
	}
}

func TestUpgradeDoesNotDowngradeOrReinstall(t *testing.T) {
	for _, current := range []string{"v1.2.3", "v1.10.0", "v2.0.0"} {
		t.Run(current, func(t *testing.T) {
			f := newFixture(t)
			result, err := f.updater.run(context.Background(), Options{Repository: "example/amw", CurrentVersion: current})
			if err != nil || result.Available || result.Updated {
				t.Fatalf("no upgrade: %+v, %v", result, err)
			}
			if len(f.requestPaths()) != 1 {
				t.Fatalf("downloaded unnecessarily: %v", f.requestPaths())
			}
		})
	}
}

func TestUpgradeFailuresKeepTheOldExecutable(t *testing.T) {
	for _, scenario := range []string{"http", "checksum mismatch", "checksum missing", "checksum duplicate", "archive path", "extra archive entry", "wrong version", "not executable", "missing asset", "prerelease", "draft", "invalid version", "cancelled"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			switch scenario {
			case "http":
				f.status = http.StatusTooManyRequests
			case "checksum mismatch":
				f.manifest = strings.Repeat("0", 64) + "  " + f.asset + "\n"
			case "checksum missing":
				f.manifest = ""
			case "checksum duplicate":
				f.manifest += f.manifest
			case "archive path":
				f.archive = archiveFixture(t, map[string]string{"../amw": f.binary})
			case "extra archive entry":
				f.archive = archiveFixture(t, map[string]string{"amw": f.binary, "extra": "unexpected"})
			case "wrong version":
				f.archive = archiveFixture(t, map[string]string{"amw": "#!/bin/sh\nprintf 'amw v9.9.9\\n'\n"})
			case "not executable":
				f.archive = archiveFixture(t, map[string]string{"amw": "invalid executable"})
			case "missing asset":
				f.latest.Assets = nil
			case "prerelease":
				f.latest.Prerelease = true
			case "draft":
				f.latest.Draft = true
			case "invalid version":
				f.latest.Tag = "../escape"
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if scenario == "archive path" || scenario == "extra archive entry" || scenario == "wrong version" || scenario == "not executable" {
				checksum := sha256.Sum256(f.archive)
				f.manifest = hex.EncodeToString(checksum[:]) + "  " + f.asset + "\n"
			}
			_, err := f.updater.run(ctx, Options{Repository: "example/amw", CurrentVersion: "v1.0.0"})
			if err == nil {
				t.Fatal("expected upgrade failure")
			}
			data, readErr := os.ReadFile(f.executable)
			if readErr != nil || string(data) != "old executable" {
				t.Fatalf("old binary changed: %q, %v", data, readErr)
			}
			entries, readErr := os.ReadDir(filepath.Dir(f.executable))
			if readErr != nil || len(entries) != 1 {
				t.Fatalf("temporary files remain: %v, %v", entries, readErr)
			}
		})
	}
}

func TestUpgradeRejectsSymlinkAndConcurrentReplacement(t *testing.T) {
	for _, scenario := range []string{"symlink", "concurrent replacement"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFixture(t)
			target := filepath.Join(t.TempDir(), "target")
			if err := os.WriteFile(target, []byte("keep target"), 0755); err != nil {
				t.Fatal(err)
			}
			if scenario == "symlink" {
				if err := os.Remove(f.executable); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, f.executable); err != nil {
					t.Fatal(err)
				}
			} else {
				f.beforeArchive = func() {
					replacement := filepath.Join(t.TempDir(), "replacement")
					if err := os.WriteFile(replacement, []byte("new installation"), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(replacement, f.executable); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := f.updater.run(context.Background(), Options{Repository: "example/amw", CurrentVersion: "v1.0.0"}); err == nil {
				t.Fatal("unexpected upgrade success")
			}
			if data, err := os.ReadFile(target); err != nil || string(data) != "keep target" {
				t.Fatal("symlink target changed")
			}
			if scenario == "concurrent replacement" {
				if data, err := os.ReadFile(f.executable); err != nil || string(data) != "new installation" {
					t.Fatal("concurrent installation overwritten")
				}
			}
		})
	}
}

func TestVersionComparison(t *testing.T) {
	for _, test := range []struct {
		latest, current string
		want            bool
	}{
		{"v1.10.0", "v1.9.9", true}, {"v1.2.3", "v1.2.3-rc.1", true}, {"v1.2.3", "v2.0.0-rc.1", false}, {"v1.2.3", "dev", true}, {"v1.2.3", "v1.2.3", false},
	} {
		got, err := isNewer(test.latest, test.current)
		if err != nil || got != test.want {
			t.Errorf("isNewer(%q,%q)=%v, %v", test.latest, test.current, got, err)
		}
	}
}
