package workspace

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

const configVersion = 1

// localConfigFile holds personal repositories, links, and repository exclusions.
// It is excluded from version control.
const localConfigFile = "config.local.toml"

type Config struct {
	Documentation        []Document   `mapstructure:"documentation"`
	Version              int          `mapstructure:"version"`
	Name                 string       `mapstructure:"name"`
	Repositories         []Repository `mapstructure:"repositories"`
	ExcludedRepositories []string     `mapstructure:"excluded_repositories"`
	// Integrations lists the agent tools whose instruction files point to AGENTS.md.
	Integrations []string `mapstructure:"integrations"`
	// LocalExcludedRepositories contains exact paths disabled in this copy only.
	LocalExcludedRepositories []string `mapstructure:"-"`
}

type Repository struct {
	Name        string   `mapstructure:"name"`
	Path        string   `mapstructure:"path"`
	URL         string   `mapstructure:"url"`
	Description string   `mapstructure:"description"`
	Type        string   `mapstructure:"type"`
	Target      string   `mapstructure:"target"`
	Tags        []string `mapstructure:"tags"`
	// Local entries are stored in config.local.toml instead of config.toml.
	Local bool `mapstructure:"-"`
}

// LoadConfig reads only the workspace's configuration, without global Viper state.
func LoadConfig(root string) (Config, error) {
	v := viper.New()
	v.SetConfigFile(filepath.Join(root, "config.toml"))
	if err := v.ReadInConfig(); err != nil {
		return Config{}, fmt.Errorf("read workspace config: %w", err)
	}
	var config Config
	if err := v.Unmarshal(&config); err != nil {
		return Config{}, fmt.Errorf("decode workspace config: %w", err)
	}
	for i := range config.Repositories {
		// Older workspaces stored links in config.toml; they move on the next save.
		config.Repositories[i].Local = config.Repositories[i].Type == "symlink"
	}
	local, excluded, err := loadLocalRepositories(root)
	if err != nil {
		return Config{}, err
	}
	config.Repositories = append(config.Repositories, local...)
	config.LocalExcludedRepositories = excluded
	for i := range config.Repositories {
		config.Repositories[i].Tags = NormalizeTags(config.Repositories[i].Tags)
	}
	for i := range config.Documentation {
		documentPath, err := documentationPath(config.Documentation[i].Path)
		if err != nil {
			return Config{}, err
		}
		config.Documentation[i].Path = documentPath
		config.Documentation[i].Description = strings.TrimSpace(config.Documentation[i].Description)
	}
	config.Integrations = normalizeIntegrations(config.Integrations)
	if err := config.validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func loadLocalRepositories(root string) ([]Repository, []string, error) {
	path := filepath.Join(root, localConfigFile)
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("toml")
	if err := v.ReadInConfig(); err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", localConfigFile, err)
	}
	var local struct {
		Repositories         []Repository `mapstructure:"repositories"`
		ExcludedRepositories []string     `mapstructure:"excluded_repositories"`
	}
	if err := v.Unmarshal(&local); err != nil {
		return nil, nil, fmt.Errorf("decode %s: %w", localConfigFile, err)
	}
	for i := range local.Repositories {
		local.Repositories[i].Local = true
	}
	return local.Repositories, normalizeExclusions(local.ExcludedRepositories), nil
}

// isPortableRemote reports whether other machines can clone the URL: a network
// URL or Git's scp-like syntax, but not a local filesystem path.
func isPortableRemote(remote string) bool {
	if remote == "" || filepath.IsAbs(remote) || strings.HasPrefix(remote, ".") {
		return false
	}
	if scheme, _, ok := strings.Cut(remote, "://"); ok {
		return scheme != "file"
	}
	// host:path, as long as the colon comes before any slash.
	colon, slash := strings.Index(remote, ":"), strings.Index(remote, "/")
	return colon > 0 && (slash < 0 || colon < slash)
}

func (config Config) validate() error {
	if config.Version != configVersion {
		return fmt.Errorf("unsupported workspace config version %d: expected %d", config.Version, configVersion)
	}
	if !validName.MatchString(config.Name) {
		return fmt.Errorf("invalid workspace name %q in config.toml", config.Name)
	}
	for _, excluded := range config.LocalExcludedRepositories {
		if _, err := exclusionPath(excluded); err != nil {
			return fmt.Errorf("%s: %w", localConfigFile, err)
		}
	}
	seen := make(map[string]bool)
	for _, excluded := range config.ExcludedRepositories {
		if _, err := exclusionPath(excluded); err != nil {
			return err
		}
	}
	for _, repo := range config.Repositories {
		if strings.TrimSpace(repo.Name) == "" || !filepath.IsLocal(repo.Path) || path.Clean(repo.Path) == "." || strings.ContainsAny(repo.Path, "\\\n\r") {
			return fmt.Errorf("invalid repository entry: name and workspace-relative path are required")
		}
		key := path.Clean(repo.Path)
		if isExcluded(repo.Path, config.ExcludedRepositories) {
			return fmt.Errorf("repository path %q is excluded: use exclude --remove first", repo.Path)
		}
		if seen[key] {
			return fmt.Errorf("duplicate repository path %q", repo.Path)
		}
		if repo.Type != "" && repo.Type != "symlink" {
			return fmt.Errorf("unsupported repository type %q", repo.Type)
		}
		if repo.Type == "symlink" && !filepath.IsAbs(repo.Target) {
			return fmt.Errorf("symlink repository %q requires an absolute target", repo.Name)
		}
		if repo.Type != "symlink" && repo.Target != "" {
			return fmt.Errorf("repository target requires type symlink")
		}
		for _, tag := range repo.Tags {
			if err := ValidateTag(tag); err != nil {
				return fmt.Errorf("repository %q: %w", repo.Name, err)
			}
		}
		seen[key] = true
	}
	documents := make(map[string]bool)
	for _, doc := range config.Documentation {
		normalized, err := documentationPath(doc.Path)
		if err != nil {
			return err
		}
		if normalized != doc.Path {
			return fmt.Errorf("documentation path %q must be normalized under docs/", doc.Path)
		}
		if strings.TrimSpace(doc.Description) == "" {
			return fmt.Errorf("documentation %q requires a description", doc.Path)
		}
		if documents[normalized] {
			return fmt.Errorf("duplicate documentation path %q", normalized)
		}
		documents[normalized] = true
	}
	for _, name := range config.Integrations {
		if _, ok := findIntegration(name); !ok {
			return fmt.Errorf("unsupported integration %q: use %s", name, strings.Join(IntegrationNames(), ", "))
		}
	}
	return nil
}

var validTag = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidateTag accepts lowercase letters, digits, dots, underscores and hyphens.
func ValidateTag(tag string) error {
	if !validTag.MatchString(tag) {
		return fmt.Errorf("invalid tag %q: use lowercase letters, digits, dots, underscores or hyphens, starting with a letter or digit", tag)
	}
	return nil
}

// NormalizeTags lowercases, trims, sorts and deduplicates tags.
func NormalizeTags(tags []string) []string {
	var result []string
	for _, tag := range tags {
		if tag = strings.ToLower(strings.TrimSpace(tag)); tag != "" {
			result = append(result, tag)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

func normalizeIntegrations(names []string) []string {
	var result []string
	for _, name := range names {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			result = append(result, name)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}

// encodeConfig writes the shared configuration, without local repositories.
func encodeConfig(config Config, previous []byte) ([]byte, error) {
	v, err := readPrevious(previous)
	if err != nil {
		return nil, err
	}
	v.Set("version", config.Version)
	v.Set("name", config.Name)
	if len(config.ExcludedRepositories) > 0 || v.IsSet("excluded_repositories") {
		v.Set("excluded_repositories", append([]string{}, config.ExcludedRepositories...))
	}
	v = setEntries(v, "repositories", encodeRepositories(config.Repositories, false))
	documents := make([]map[string]any, 0, len(config.Documentation))
	for _, doc := range config.Documentation {
		documents = append(documents, map[string]any{"path": doc.Path, "description": doc.Description})
	}
	v = setEntries(v, "documentation", documents)
	if len(config.Integrations) > 0 || v.IsSet("integrations") {
		v.Set("integrations", append([]string{}, config.Integrations...))
	}
	return writeViper(v)
}

// encodeLocalConfig writes config.local.toml; it returns nil when the file is
// neither needed nor present.
func encodeLocalConfig(config Config, previous fileState) ([]byte, error) {
	repos := encodeRepositories(config.Repositories, true)
	if len(repos) == 0 && len(config.LocalExcludedRepositories) == 0 && !previous.exists {
		return nil, nil
	}
	v, err := readPrevious(previous.data)
	if err != nil {
		return nil, err
	}
	if len(config.LocalExcludedRepositories) > 0 || v.IsSet("excluded_repositories") {
		v.Set("excluded_repositories", append([]string{}, config.LocalExcludedRepositories...))
	}
	return writeViper(setEntries(v, "repositories", repos))
}

func readPrevious(previous []byte) (*viper.Viper, error) {
	v := viper.New()
	v.SetConfigType("toml")
	if len(previous) > 0 {
		if err := v.ReadConfig(bytes.NewReader(previous)); err != nil {
			return nil, fmt.Errorf("read workspace config: %w", err)
		}
	}
	return v, nil
}

// setEntries omits an empty table array so entries can also be added by hand.
func setEntries(v *viper.Viper, key string, entries []map[string]any) *viper.Viper {
	if len(entries) > 0 {
		v.Set(key, entries)
		return v
	}
	settings := v.AllSettings()
	delete(settings, key)
	result := viper.New()
	result.SetConfigType("toml")
	for key, value := range settings {
		result.Set(key, value)
	}
	return result
}

func writeViper(v *viper.Viper) ([]byte, error) {
	var output bytes.Buffer
	if err := v.WriteConfigTo(&output); err != nil {
		return nil, fmt.Errorf("encode workspace config: %w", err)
	}
	// An empty document must still be written: nil means "leave unchanged" to
	// workspaceWrite, which would retain the last removed local repository.
	return append([]byte{}, output.Bytes()...), nil
}

func encodeRepositories(all []Repository, local bool) []map[string]any {
	repos := make([]map[string]any, 0, len(all))
	for _, repo := range all {
		if repo.Local != local {
			continue
		}
		entry := map[string]any{"name": repo.Name, "path": path.Clean(repo.Path), "description": repo.Description}
		if repo.URL != "" {
			entry["url"] = repo.URL
		}
		if repo.Type != "" {
			entry["type"] = repo.Type
			entry["target"] = repo.Target
		}
		if len(repo.Tags) > 0 {
			entry["tags"] = repo.Tags
		}
		repos = append(repos, entry)
	}
	return repos
}

// sameSettings reports whether two TOML documents hold the same values, so
// that a hand-formatted file is not rewritten when nothing changed.
func sameSettings(a, b []byte) bool {
	parse := func(data []byte) (map[string]any, bool) {
		v := viper.New()
		v.SetConfigType("toml")
		if err := v.ReadConfig(bytes.NewReader(data)); err != nil {
			return nil, false
		}
		return v.AllSettings(), true
	}
	first, ok := parse(a)
	if !ok {
		return false
	}
	second, ok := parse(b)
	return ok && reflect.DeepEqual(first, second)
}
