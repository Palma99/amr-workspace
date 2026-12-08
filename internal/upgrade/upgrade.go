// Package upgrade installs verified release binaries without requiring a workspace.
package upgrade

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxBinarySize = 100 << 20

var (
	repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)
	versionPattern    = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)(-[A-Za-z0-9][A-Za-z0-9.-]*)?$`)
)

type Options struct {
	Repository     string
	CurrentVersion string
	CheckOnly      bool
}

type Result struct {
	CurrentVersion, LatestVersion, Path string
	Available, Updated                  bool
}

type release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

type updater struct {
	client                 *http.Client
	apiBase, downloadBase  string
	platform, architecture string
	executable             func() (string, error)
}

// Run checks the latest stable release and optionally replaces the running binary.
func Run(ctx context.Context, options Options) (Result, error) {
	updater := updater{
		client: &http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("release redirects must use HTTPS")
			}
			if len(via) >= 10 {
				return fmt.Errorf("too many release redirects")
			}
			return nil
		}},
		apiBase: "https://api.github.com", downloadBase: "https://github.com",
		platform: runtime.GOOS, architecture: runtime.GOARCH, executable: executablePath,
	}
	return updater.run(ctx, options)
}

// A symlink invocation can belong to a package manager; let that manager update it.
func executablePath() (string, error) {
	invoked, err := exec.LookPath(os.Args[0])
	if err == nil {
		info, statErr := os.Lstat(invoked)
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("amw was invoked through a symbolic link; update it through its installer or package manager")
		}
	}
	return os.Executable()
}

func (u updater) run(ctx context.Context, options Options) (Result, error) {
	result := Result{CurrentVersion: options.CurrentVersion}
	repo := options.Repository
	if !repositoryPattern.MatchString(repo) || strings.HasSuffix(repo, "/.") || strings.HasSuffix(repo, "/..") {
		return result, fmt.Errorf("release repository is not configured: use an official release or supply --repo OWNER/REPOSITORY")
	}
	if (u.platform != "darwin" && u.platform != "linux") || (u.architecture != "amd64" && u.architecture != "arm64") {
		return result, fmt.Errorf("no release binary is available for %s/%s", u.platform, u.architecture)
	}
	data, err := u.fetch(ctx, u.apiBase+"/repos/"+repo+"/releases/latest", 2<<20)
	if err != nil {
		return result, fmt.Errorf("check latest release: %w", err)
	}
	var latest release
	if err := json.Unmarshal(data, &latest); err != nil {
		return result, fmt.Errorf("decode latest release: %w", err)
	}
	if latest.Draft || latest.Prerelease || strings.Contains(latest.Tag, "-") {
		return result, fmt.Errorf("the latest release is not a stable version")
	}
	newer, err := isNewer(latest.Tag, options.CurrentVersion)
	if err != nil {
		return result, err
	}
	result.LatestVersion = latest.Tag
	result.Available = newer
	if !newer {
		return result, nil
	}
	asset := fmt.Sprintf("amr-workspace_%s_%s_%s.tar.gz", latest.Tag, u.platform, u.architecture)
	for _, required := range []string{asset, "checksums.txt"} {
		found := false
		for _, candidate := range latest.Assets {
			if candidate.Name == required {
				found = true
				break
			}
		}
		if !found {
			return result, fmt.Errorf("release %s is missing %s", latest.Tag, required)
		}
	}
	if options.CheckOnly {
		return result, nil
	}
	executable, err := u.executable()
	if err != nil {
		return result, err
	}
	original, err := os.Lstat(executable)
	if err != nil {
		return result, err
	}
	if !original.Mode().IsRegular() {
		return result, fmt.Errorf("cannot upgrade a symbolic link or non-regular executable: %s", executable)
	}
	staging, err := os.MkdirTemp(filepath.Dir(executable), ".amw-upgrade-")
	if err != nil {
		return result, fmt.Errorf("cannot write next to %s; rerun the installer with a writable --bin-dir: %w", executable, err)
	}
	defer os.RemoveAll(staging)
	releaseURL := u.downloadBase + "/" + repo + "/releases/download/" + latest.Tag + "/"
	manifest, err := u.fetch(ctx, releaseURL+"checksums.txt", 1<<20)
	if err != nil {
		return result, fmt.Errorf("download checksums: %w", err)
	}
	expected, err := releaseChecksum(manifest, asset)
	if err != nil {
		return result, err
	}
	archivePath := filepath.Join(staging, "release.tar.gz")
	archive, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, err
	}
	hash := sha256.New()
	downloadErr := u.download(ctx, releaseURL+asset, io.MultiWriter(archive, hash), maxBinarySize)
	closeErr := archive.Close()
	if err := errors.Join(downloadErr, closeErr); err != nil {
		return result, fmt.Errorf("download release binary: %w", err)
	}
	if hex.EncodeToString(hash.Sum(nil)) != expected {
		return result, fmt.Errorf("release checksum mismatch; installed binary was not changed")
	}
	stagedBinary := filepath.Join(staging, "amw")
	if err := extractBinary(archivePath, stagedBinary); err != nil {
		return result, err
	}
	if err := os.Chmod(stagedBinary, original.Mode().Perm()); err != nil {
		return result, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(checkCtx, stagedBinary, "--version").Output()
	if err != nil {
		return result, fmt.Errorf("downloaded binary could not run; installed binary was not changed: %w", err)
	}
	if strings.TrimSpace(string(output)) != "amw "+latest.Tag {
		return result, fmt.Errorf("downloaded binary reports an unexpected version; installed binary was not changed")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	current, err := os.Lstat(executable)
	if err != nil {
		return result, err
	}
	if !os.SameFile(original, current) || original.Size() != current.Size() || !original.ModTime().Equal(current.ModTime()) {
		return result, fmt.Errorf("installed binary changed during upgrade; retry the command")
	}
	if err := os.Rename(stagedBinary, executable); err != nil {
		return result, fmt.Errorf("replace executable: %w", err)
	}
	result.Path = executable
	result.Updated = true
	return result, nil
}

func (u updater) fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	var output strings.Builder
	if err := u.download(ctx, url, &output, limit); err != nil {
		return nil, err
	}
	return []byte(output.String()), nil
}

func (u updater) download(ctx context.Context, url string, destination io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "amw-upgrade")
	if strings.HasPrefix(url, u.apiBase+"/repos/") {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	}
	response, err := u.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub returned HTTP %d; check release availability, network access, and API rate limits", response.StatusCode)
	}
	size, err := io.Copy(destination, io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if size > limit {
		return fmt.Errorf("release response exceeds the allowed size")
	}
	return nil
}

func releaseChecksum(manifest []byte, asset string) (string, error) {
	expected := ""
	scanner := bufio.NewScanner(strings.NewReader(string(manifest)))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 || fields[1] != asset {
			continue
		}
		digest, err := hex.DecodeString(fields[0])
		if expected != "" || err != nil || len(digest) != sha256.Size {
			return "", fmt.Errorf("invalid or duplicate checksum for %s", asset)
		}
		expected = hex.EncodeToString(digest)
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if expected == "" {
		return "", fmt.Errorf("release has no checksum for %s", asset)
	}
	return expected, nil
}

func extractBinary(archivePath, destination string) error {
	archive, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	compressed, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer compressed.Close()
	reader := tar.NewReader(io.LimitReader(compressed, maxBinarySize+(1<<20)))
	header, err := reader.Next()
	if err != nil {
		return fmt.Errorf("read release archive: %w", err)
	}
	if header.Name != "amw" || (header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA) || header.Size <= 0 || header.Size > maxBinarySize {
		return fmt.Errorf("unexpected release archive contents")
	}
	binary, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, copyErr := io.CopyN(binary, reader, header.Size)
	syncErr := binary.Sync()
	closeErr := binary.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return err
	}
	if _, err := reader.Next(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("release archive must contain only the amw binary")
	}
	return nil
}

func isNewer(latest, current string) (bool, error) {
	parse := func(value string) ([3]uint64, bool, error) {
		var numbers [3]uint64
		match := versionPattern.FindStringSubmatch(value)
		if match == nil {
			return numbers, false, fmt.Errorf("unsupported release version %q", value)
		}
		for i := range numbers {
			n, err := strconv.ParseUint(match[i+1], 10, 64)
			if err != nil {
				return numbers, false, fmt.Errorf("invalid release version %q", value)
			}
			numbers[i] = n
		}
		return numbers, match[4] != "", nil
	}
	newest, _, err := parse(latest)
	if err != nil {
		return false, err
	}
	if current == "dev" {
		return true, nil
	}
	installed, prerelease, err := parse(current)
	if err != nil {
		return false, err
	}
	for i := range newest {
		if newest[i] != installed[i] {
			return newest[i] > installed[i], nil
		}
	}
	return prerelease, nil
}
