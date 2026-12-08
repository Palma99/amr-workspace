package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Document registers a shared file under docs/, with a description for agent selection.
type Document struct {
	Path        string `mapstructure:"path"`
	Description string `mapstructure:"description"`
}

// documentationPath accepts either docs/relative/file or relative/file, always
// interpreted from the workspace's docs directory, never the invocation directory.
func documentationPath(reference string) (string, error) {
	if strings.TrimSpace(reference) == "" || strings.ContainsAny(reference, "\\\n\r\x00") || !filepath.IsLocal(reference) {
		return "", fmt.Errorf("invalid documentation path %q: use a file path under docs/", reference)
	}
	for strings.HasPrefix(reference, "./") {
		reference = strings.TrimPrefix(reference, "./")
	}
	relative := strings.TrimPrefix(reference, "docs/")
	if !filepath.IsLocal(relative) || path.Clean(relative) == "." || path.Clean(reference) == "docs" || strings.HasSuffix(reference, "/") {
		return "", fmt.Errorf("invalid documentation path %q: use a file path under docs/", reference)
	}
	return "docs/" + path.Clean(relative), nil
}

// inspectDocumentation rejects links in every component and never reads document bodies.
// A missing file or parent is allowed so stale registrations do not block sync.
func inspectDocumentation(root, relative string) (bool, error) {
	current := root
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if i == len(parts)-1 {
			if !info.Mode().IsRegular() {
				return false, fmt.Errorf("documentation must be a regular file: %s", relative)
			}
		} else if !info.IsDir() {
			return false, fmt.Errorf("documentation parent must be a directory without a symlink: %s", current)
		}
	}
	return true, nil
}

// AddDocumentation creates a missing empty file, or registers an existing file
// without changing it. Re-registering the same path updates its description.
func AddDocumentation(ctx context.Context, start, reference, description string) (document Document, err error) {
	if err = ctx.Err(); err != nil {
		return Document{}, err
	}
	root, err := Find(start)
	if err != nil {
		return Document{}, err
	}
	relative, err := documentationPath(reference)
	if err != nil {
		return Document{}, err
	}
	description = strings.TrimSpace(description)
	if description == "" {
		return Document{}, fmt.Errorf("documentation description is required")
	}
	config, err := LoadConfig(root)
	if err != nil {
		return Document{}, err
	}
	document = Document{Path: relative, Description: description}
	updated := false
	for i, doc := range config.Documentation {
		if doc.Path == relative {
			config.Documentation[i] = document
			updated = true
			break
		}
	}
	if !updated {
		config.Documentation = append(config.Documentation, document)
	}
	if err = config.validate(); err != nil {
		return Document{}, err
	}
	exists, err := inspectDocumentation(root, relative)
	if err != nil {
		return Document{}, err
	}
	var createdDirectories []string
	createdFile := false
	destination := filepath.Join(root, filepath.FromSlash(relative))
	defer func() {
		if err == nil {
			return
		}
		if createdFile {
			err = errors.Join(err, os.Remove(destination))
		}
		for i := len(createdDirectories) - 1; i >= 0; i-- {
			err = errors.Join(err, os.Remove(createdDirectories[i]))
		}
	}()
	if !exists {
		current := root
		for _, part := range strings.Split(path.Dir(relative), "/") {
			current = filepath.Join(current, part)
			created, createErr := ensureDirectory(current)
			if createErr != nil {
				return Document{}, createErr
			}
			if created {
				createdDirectories = append(createdDirectories, current)
			}
		}
		// O_EXCL preserves files that appeared after inspection.
		file, createErr := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if createErr != nil {
			return Document{}, createErr
		}
		createdFile = true
		if err = file.Close(); err != nil {
			return Document{}, err
		}
	}
	if err = ctx.Err(); err != nil {
		return Document{}, err
	}
	if err = saveWorkspace(root, config); err != nil {
		return Document{}, err
	}
	return document, nil
}
