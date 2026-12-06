package workspace

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func inspectRepository(ctx context.Context, root, dir string) (Repository, bool, error) {
	if _, err := os.Lstat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		return Repository{}, false, nil
	} else if err != nil {
		return Repository{}, false, err
	}
	if _, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err != nil {
		return Repository{}, false, fmt.Errorf("inspect Git repository %s: %w", dir, err)
	}
	output, err := exec.CommandContext(ctx, "git", "-C", dir, "config", "--get", "remote.origin.url").Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return Repository{}, false, fmt.Errorf("read origin for %s: %w", dir, err)
		}
	}
	remote, err := sanitizeRemote(strings.TrimSpace(string(output)))
	if err != nil {
		return Repository{}, false, err
	}
	relative, err := filepath.Rel(root, dir)
	if err != nil {
		return Repository{}, false, err
	}
	return Repository{Name: filepath.Base(dir), Path: filepath.ToSlash(relative), URL: remote}, true, nil
}

func sanitizeRemote(source string) (string, error) {
	if !strings.Contains(source, "://") {
		return source, nil // Includes Git's SSH syntax user@host:path.
	}
	parsed, err := url.Parse(source)
	if err != nil {
		return "", fmt.Errorf("invalid remote URL") // Do not echo embedded credentials.
	}
	if strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https") {
		parsed.User = nil
	} else if parsed.User != nil {
		parsed.User = url.User(parsed.User.Username())
	}
	parsed.RawQuery, parsed.Fragment, parsed.RawFragment = "", "", ""
	parsed.ForceQuery = false
	return parsed.String(), nil
}
