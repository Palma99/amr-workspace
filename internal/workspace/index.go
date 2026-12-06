package workspace

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"amr-workspace/internal/bootstrap"
)

const indexStart = "<!-- amr-workspace:repositories:start -->"
const indexEnd = "<!-- amr-workspace:repositories:end -->"

func renderIndex(config Config, previous []byte, exists bool) ([]byte, error) {
	repos := make([]bootstrap.Repository, 0, len(config.Repositories))
	for _, repo := range config.Repositories {
		link := (&url.URL{Path: repo.Path}).EscapedPath()
		link = strings.NewReplacer("(", "%28", ")", "%29", ":", "%3A").Replace(link)
		repos = append(repos, bootstrap.Repository{
			Name: markdownText(repo.Name), Path: link, Description: markdownText(repo.Description),
		})
	}
	generated, err := bootstrap.RenderAgents(config.Name, repos)
	if err != nil || !exists {
		return generated, err
	}
	old := string(previous)
	start, end := strings.Index(old, indexStart), strings.Index(old, indexEnd)
	full := string(generated)
	section := full[strings.Index(full, indexStart) : strings.Index(full, indexEnd)+len(indexEnd)]
	if start < 0 && end < 0 {
		return []byte(old + "\n\n" + section + "\n"), nil
	}
	if start < 0 || end < start || strings.Count(old, indexStart) != 1 || strings.Count(old, indexEnd) != 1 {
		return nil, fmt.Errorf("invalid repository index markers in agents.md: repair them before updating the workspace")
	}
	return []byte(old[:start] + section + old[end+len(indexEnd):]), nil
}

func markdownText(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`", "<", "&lt;", ">", "&gt;").Replace(value)
}

type fileState struct {
	data   []byte
	mode   os.FileMode
	exists bool
}

func readState(path string) (fileState, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return fileState{mode: 0644}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	if !info.Mode().IsRegular() {
		return fileState{}, fmt.Errorf("expected a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	return fileState{data: data, mode: info.Mode().Perm(), exists: true}, err
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".amr-write-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func saveWorkspace(root string, config Config) error {
	if err := config.validate(); err != nil {
		return err
	}
	// Sanitize all entries, including URLs supplied by manually edited configs.
	for i := range config.Repositories {
		remote, err := sanitizeRemote(config.Repositories[i].URL)
		if err != nil {
			return err
		}
		config.Repositories[i].URL = remote
	}
	configPath, indexPath := filepath.Join(root, "config.toml"), filepath.Join(root, "agents.md")
	oldConfig, err := readState(configPath)
	if err != nil {
		return err
	}
	oldIndex, err := readState(indexPath)
	if err != nil {
		return err
	}
	configData, err := encodeConfig(config, oldConfig.data)
	if err != nil {
		return err
	}
	indexData, err := renderIndex(config, oldIndex.data, oldIndex.exists)
	if err != nil {
		return err
	}
	if err := atomicWrite(configPath, configData, oldConfig.mode); err != nil {
		return err
	}
	if err := atomicWrite(indexPath, indexData, oldIndex.mode); err != nil {
		var rollbackErr error
		if oldConfig.exists {
			rollbackErr = atomicWrite(configPath, oldConfig.data, oldConfig.mode)
		} else {
			rollbackErr = os.Remove(configPath)
		}
		if rollbackErr != nil {
			return fmt.Errorf("write agents.md: %w; restore config.toml: %v", err, rollbackErr)
		}
		return fmt.Errorf("write agents.md: %w", err)
	}
	return nil
}
