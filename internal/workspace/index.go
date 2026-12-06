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
		repos = append(repos, bootstrap.Repository{
			Name: markdownText(repo.Name), Path: indexLink(repo.Path), Description: markdownText(repo.Description),
			Tags: tagList(repo.Tags),
		})
	}
	tagGroups, _ := groupByTag(config.Repositories)
	groups := make([]bootstrap.Group, 0, len(tagGroups))
	for _, group := range tagGroups {
		links := make([]string, 0, len(group.Repositories))
		for _, repo := range group.Repositories {
			links = append(links, "["+markdownText(repo.Name)+"]("+indexLink(repo.Path)+"/)")
		}
		groups = append(groups, bootstrap.Group{Tag: group.Tag, Repositories: strings.Join(links, ", ")})
	}
	generated, err := bootstrap.RenderAgents(config.Name, repos, groups)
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

func indexLink(repoPath string) string {
	link := (&url.URL{Path: repoPath}).EscapedPath()
	return strings.NewReplacer("(", "%28", ")", "%29", ":", "%3A").Replace(link)
}

// tagList formats validated tags as inline code, which needs no escaping.
func tagList(tags []string) string {
	quoted := make([]string, len(tags))
	for i, tag := range tags {
		quoted[i] = "`" + tag + "`"
	}
	return strings.Join(quoted, ", ")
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

type workspaceWrite struct {
	configPath, indexPath string
	oldConfig, oldIndex   fileState
	configData, indexData []byte
}

func saveWorkspace(root string, config Config) error {
	write, err := prepareWorkspace(root, config)
	if err != nil {
		return err
	}
	return write.save()
}

// prepareWorkspace validates and renders both files without modifying the workspace.
func prepareWorkspace(root string, config Config) (*workspaceWrite, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}
	// Sanitize all entries, including URLs supplied by manually edited configs.
	for i := range config.Repositories {
		remote, err := sanitizeRemote(config.Repositories[i].URL)
		if err != nil {
			return nil, err
		}
		config.Repositories[i].URL = remote
	}
	configPath, indexPath := filepath.Join(root, "config.toml"), filepath.Join(root, "agents.md")
	oldConfig, err := readState(configPath)
	if err != nil {
		return nil, err
	}
	oldIndex, err := readState(indexPath)
	if err != nil {
		return nil, err
	}
	configData, err := encodeConfig(config, oldConfig.data)
	if err != nil {
		return nil, err
	}
	indexData, err := renderIndex(config, oldIndex.data, oldIndex.exists)
	if err != nil {
		return nil, err
	}
	return &workspaceWrite{configPath: configPath, indexPath: indexPath, oldConfig: oldConfig, oldIndex: oldIndex, configData: configData, indexData: indexData}, nil
}

func (write *workspaceWrite) save() error {
	if err := atomicWrite(write.configPath, write.configData, write.oldConfig.mode); err != nil {
		return err
	}
	if err := atomicWrite(write.indexPath, write.indexData, write.oldIndex.mode); err != nil {
		var rollbackErr error
		if write.oldConfig.exists {
			rollbackErr = atomicWrite(write.configPath, write.oldConfig.data, write.oldConfig.mode)
		} else {
			rollbackErr = os.Remove(write.configPath)
		}
		if rollbackErr != nil {
			return fmt.Errorf("write agents.md: %w; restore config.toml: %v", err, rollbackErr)
		}
		return fmt.Errorf("write agents.md: %w", err)
	}
	return nil
}
