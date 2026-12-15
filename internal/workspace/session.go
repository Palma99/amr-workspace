package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Workspace holds one catalog snapshot for the duration of a command.
// Directory locks survive atomic replacements and disappear on process exit.
type Workspace struct {
	Root   string
	Config Config
	locks  []*os.File
}

func (w *Workspace) close() {
	for _, file := range w.locks {
		file.Close()
	}
}

func (w *Workspace) lockDirectory(dir string) error {
	file, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if err == syscall.EWOULDBLOCK {
			return fmt.Errorf("workspace busy: another amw command is running in %s", dir)
		}
		return fmt.Errorf("lock workspace: %w", err)
	}
	w.locks = append(w.locks, file)
	return nil
}

func lockWorkspace(root string) (*Workspace, error) {
	w := &Workspace{Root: root}
	if err := w.lockDirectory(root); err != nil {
		return nil, err
	}
	// Git's info/exclude is shared by all worktrees of the clone.
	common, _, err := gitDirectories(root)
	if err == nil && common != "" {
		err = w.lockDirectory(common)
	}
	if err != nil {
		w.close()
		return nil, err
	}
	return w, nil
}

// A generic config.toml (even with name and version) is not an AMW workspace.
// Older releases wrote an identifiable managed block to the shared .gitignore.
func identified(root string) (bool, error) {
	state, err := readState(filepath.Join(root, "config.toml"))
	if err != nil || !state.exists {
		return false, err
	}
	if v, err := readPrevious(state.data); err == nil && v.IsSet("amw") {
		return v.Get("amw") == true, nil
	}
	ignore, err := readState(filepath.Join(root, ".gitignore"))
	if err != nil {
		return false, err
	}
	start, end, err := managedBounds(string(ignore.data), gitignoreStart, gitignoreEnd, ".gitignore")
	if err != nil {
		return false, err
	}
	return start >= 0 && end > start, nil
}

func requireIdentity(root string) error {
	known, err := identified(root)
	if err != nil {
		return err
	}
	if !known {
		return fmt.Errorf("not an amr-workspace workspace: missing AMW identifier (for legacy workspaces run amw init --adopt)")
	}
	return nil
}

func findRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		known, err := identified(dir)
		if err != nil {
			return "", err
		}
		if known {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("workspace not found: run amw init or amw create first")
		}
		dir = parent
	}
}

func openWorkspace(start string) (*Workspace, error) {
	return openCatalog(start, LoadConfig)
}

func openCatalog(start string, load func(string) (Config, error)) (*Workspace, error) {
	root, err := findRoot(start)
	if err != nil {
		return nil, err
	}
	w, err := lockWorkspace(root)
	if err != nil {
		return nil, err
	}
	if err = requireIdentity(root); err == nil {
		w.Config, err = load(root)
	}
	if err != nil {
		w.close()
		return nil, err
	}
	return w, nil
}

// A fresh sync can take minutes. Refresh just the generated index afterwards,
// without writing an old snapshot back over a teammate's configuration.
func refreshIndex(root string) error {
	if err := requireIdentity(root); err != nil {
		return err
	}
	config, err := LoadConfig(root)
	if err != nil {
		return err
	}
	path := filepath.Join(root, "AGENTS.md")
	old, err := readState(path)
	if err != nil {
		return err
	}
	data, err := renderIndex(root, config)
	if err != nil {
		return err
	}
	return (&workspaceWrite{files: []pendingFile{{path: path, old: old, data: data}}}).save()
}
