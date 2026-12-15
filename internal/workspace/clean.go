package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type CleanOptions struct {
	DryRun bool
}

type CleanAction string

const (
	CleanRemove CleanAction = "remove"
	CleanUpdate CleanAction = "update"
	CleanKeep   CleanAction = "keep"
)

type CleanResult struct {
	Path    string
	Action  CleanAction
	Message string
}

// Clean removes AMR metadata from the specified workspace root, never its projects.
func Clean(ctx context.Context, start string, options CleanOptions, report func(CleanResult) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := filepath.Abs(start)
	if err != nil {
		return err
	}
	ws, err := lockWorkspace(root)
	if err != nil {
		return err
	}
	defer ws.close()
	configState, err := readState(filepath.Join(root, "config.toml"))
	if err != nil {
		return err
	}
	if !configState.exists {
		return fmt.Errorf("AMR configuration not found in the current directory; run clean from the workspace root")
	}
	if err := requireIdentity(root); err != nil {
		return err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	indexState, err := readState(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		return err
	}
	results := []CleanResult{{Path: "config.toml", Action: CleanRemove, Message: "AMR workspace configuration"}}
	if indexState.exists {
		results = append(results, CleanResult{Path: "AGENTS.md", Action: CleanRemove, Message: "generated local agent instructions and index"})
	}
	var emptyDirectories []int
	for _, name := range []string{".agents", "docs", "repositories"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		result := CleanResult{Path: name, Action: CleanKeep, Message: "project data, content or symbolic link preserved"}
		registered := false
		for _, repo := range config.Repositories {
			if filepath.Clean(filepath.FromSlash(repo.Path)) == name {
				registered = true
			}
		}
		if info.IsDir() && !registered {
			entries, err := os.ReadDir(filepath.Join(root, name))
			if err != nil {
				return err
			}
			if len(entries) == 0 {
				result.Action, result.Message = CleanRemove, "empty workspace directory"
				emptyDirectories = append(emptyDirectories, len(results))
			}
		}
		results = append(results, result)
	}
	teamChanges, err := planCleanTeamFiles(root)
	if err != nil {
		return err
	}
	integrationChanges, err := planCleanIntegrations(root)
	if err != nil {
		return err
	}
	for i, change := range append(teamChanges, integrationChanges...) {
		action := CleanRemove
		if change.result.Action == IntegrationUpdated {
			action = CleanUpdate
		}
		message := change.result.Message
		if i >= len(teamChanges) {
			message = "agent integration: " + message
		}
		results = append(results, CleanResult{Path: change.result.File, Action: action, Message: message})
	}
	integrationChanges = append(teamChanges, integrationChanges...)
	if !options.DryRun {
		if err := applyCleanMetadata(ctx, root, configState, indexState, nil, os.Remove); err != nil {
			return err
		}
		// Only remove empty directories. A concurrent new file makes Remove fail
		// harmlessly; nothing inside a directory is ever recursively deleted.
		for _, i := range emptyDirectories {
			path := filepath.Join(root, results[i].Path)
			info, err := os.Lstat(path)
			if err != nil || !info.IsDir() {
				results[i].Action, results[i].Message = CleanKeep, "directory changed during cleanup; retained"
				continue
			}
			if err := os.Remove(path); err != nil {
				results[i].Action, results[i].Message = CleanKeep, "directory retained: "+err.Error()
			}
		}
		if err := applyIntegrations(integrationChanges, nil); err != nil {
			return fmt.Errorf("clean agent integration files: %w", err)
		}
	}
	if report != nil {
		for _, result := range results {
			if err := report(result); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyCleanMetadata(ctx context.Context, root string, configState, indexState fileState, remaining []byte, remove func(string) error) error {
	for name, expected := range map[string]fileState{"config.toml": configState, "AGENTS.md": indexState} {
		current, err := readState(filepath.Join(root, name))
		if err != nil {
			return err
		}
		if current.exists != expected.exists || !bytes.Equal(current.data, expected.data) || current.mode != expected.mode {
			return fmt.Errorf("%s changed while preparing clean; no files removed", name)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	indexPath := filepath.Join(root, "AGENTS.md")
	changed := indexState.exists && (remaining == nil || !bytes.Equal(remaining, indexState.data))
	if changed {
		var err error
		if remaining == nil {
			err = remove(indexPath)
		} else {
			err = atomicWrite(indexPath, remaining, indexState.mode)
		}
		if err != nil {
			return err
		}
	}
	err := ctx.Err()
	if err == nil {
		err = remove(filepath.Join(root, "config.toml"))
	}
	if err != nil && changed {
		if rollbackErr := atomicWrite(indexPath, indexState.data, indexState.mode); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("restore AGENTS.md: %w", rollbackErr))
		}
	}
	return err
}
