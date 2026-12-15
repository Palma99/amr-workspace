package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"amr-workspace/internal/bootstrap"
)

const indexStart = "<!-- amr-workspace:repositories:start -->"
const indexEnd = "<!-- amr-workspace:repositories:end -->"

const customAgentsFile = "agents.custom.md"

// renderIndex composes the local agent entry point from the active catalog and
// team instructions. Its entire content is generated; edits belong in customAgentsFile.
func renderIndex(root string, config Config) ([]byte, error) {
	active := config.activeRepositories()
	repos := make([]bootstrap.Repository, 0, len(active))
	for _, repo := range active {
		description := repo.Description
		if strings.TrimSpace(description) == "" {
			description = "Description not set."
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(repo.Path), ".git")); err != nil {
			description += " (not available locally; run amw sync)"
		}
		repos = append(repos, bootstrap.Repository{Name: markdownText(repo.Name), Path: indexLink(repo.Path), Description: markdownText(description), Tags: tagList(repo.Tags)})
	}
	tagGroups, _ := groupByTag(active)
	groups := make([]bootstrap.Group, 0, len(tagGroups))
	for _, group := range tagGroups {
		groups = append(groups, bootstrap.Group{Tag: group.Tag, Repositories: repositoryLinks(group.Repositories)})
	}
	var documentation []bootstrap.Document
	for _, doc := range config.Documentation {
		exists, err := inspectDocumentation(root, doc.Path)
		if err != nil {
			return nil, err
		}
		if exists {
			documentation = append(documentation, bootstrap.Document{Path: indexLink(doc.Path), Label: markdownText(doc.Path), Description: markdownText(doc.Description)})
		}
	}
	generated, err := bootstrap.RenderAgents(config.Name, repos, groups, documentation)
	if err != nil {
		return nil, err
	}
	custom, err := readState(filepath.Join(root, customAgentsFile))
	if err != nil {
		return nil, err
	}
	if custom.exists && len(bytes.TrimSpace(custom.data)) > 0 {
		generated = append(generated, []byte("\n## Team instructions\n\n")...)
		generated = append(generated, custom.data...)
		generated = append(generated, '\n')
	}
	return generated, nil
}

func filterLocal(repos []Repository, local bool) []Repository {
	var result []Repository
	for _, repo := range repos {
		if repo.Local == local {
			result = append(result, repo)
		}
	}
	return result
}

func repositoryLinks(repos []Repository) string {
	links := make([]string, 0, len(repos))
	for _, repo := range repos {
		links = append(links, "["+markdownText(repo.Name)+"]("+indexLink(repo.Path)+"/)")
	}
	return strings.Join(links, ", ")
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

// pendingFile is a workspace file to replace, to remove, or to leave alone
// when data is nil and remove is false.
type pendingFile struct {
	path         string
	old          fileState
	data         []byte
	remove       bool
	createParent bool
}

type workspaceWrite struct {
	files []pendingFile
}

func saveWorkspace(root string, config Config) error {
	write, err := prepareWorkspace(root, config)
	if err != nil {
		return err
	}
	return write.save()
}

// prepareWorkspace validates and renders every managed file without modifying the workspace.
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
	write := &workspaceWrite{}
	renderers := []struct {
		name   string
		render func(fileState) ([]byte, error)
	}{
		{"config.toml", func(old fileState) ([]byte, error) { return encodeConfig(config, old.data) }},
		{localConfigFile, func(old fileState) ([]byte, error) { return encodeLocalConfig(config, old) }},
		{"AGENTS.md", func(fileState) ([]byte, error) { return renderIndex(root, config) }},
		{".gitignore", func(old fileState) ([]byte, error) { return renderGitignore(config, old) }},
	}
	for _, renderer := range renderers {
		path := filepath.Join(root, renderer.name)
		old, err := readState(path)
		if err != nil {
			return nil, err
		}
		data, err := renderer.render(old)
		if err != nil {
			return nil, err
		}
		if strings.HasSuffix(renderer.name, ".toml") && old.exists && data != nil && sameSettings(old.data, data) {
			data = nil // Keep the existing formatting and comments.
		}
		file := pendingFile{path: path, old: old, data: data}
		write.files = append(write.files, file)
	}
	exclude, err := prepareGitExclude(root, config)
	if err != nil {
		return nil, err
	}
	if exclude != nil {
		write.files = append(write.files, *exclude)
	}
	return write, nil
}

// save writes every file and restores the previous ones if any write fails.
func (write *workspaceWrite) save() error {
	for i, file := range write.files {
		if !file.changes() {
			continue
		}
		var err error
		if file.remove {
			err = os.Remove(file.path)
		} else {
			if file.createParent {
				err = os.MkdirAll(filepath.Dir(file.path), 0755)
			}
			if err == nil {
				err = atomicWrite(file.path, file.data, file.old.mode)
			}
		}
		if err != nil {
			var rollbackErrs []error
			for _, done := range write.files[:i] {
				if !done.changes() {
					continue
				}
				var rollbackErr error
				if done.old.exists {
					rollbackErr = atomicWrite(done.path, done.old.data, done.old.mode)
				} else {
					rollbackErr = os.Remove(done.path)
				}
				if rollbackErr != nil {
					rollbackErrs = append(rollbackErrs, fmt.Errorf("restore %s: %w", filepath.Base(done.path), rollbackErr))
				}
			}
			return errors.Join(append([]error{fmt.Errorf("write %s: %w", filepath.Base(file.path), err)}, rollbackErrs...)...)
		}
	}
	return nil
}

func (file pendingFile) changes() bool {
	if file.remove {
		return true
	}
	return file.data != nil && !(file.old.exists && bytes.Equal(file.data, file.old.data))
}
