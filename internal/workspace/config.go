package workspace

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

const configVersion = 1

type Config struct {
	Version      int          `mapstructure:"version"`
	Name         string       `mapstructure:"name"`
	Repositories []Repository `mapstructure:"repositories"`
	// Integrations lists the agent tools whose instruction files point to agents.md.
	Integrations []string `mapstructure:"integrations"`
}

type Repository struct {
	Name        string   `mapstructure:"name"`
	Path        string   `mapstructure:"path"`
	URL         string   `mapstructure:"url"`
	Description string   `mapstructure:"description"`
	Type        string   `mapstructure:"type"`
	Target      string   `mapstructure:"target"`
	Tags        []string `mapstructure:"tags"`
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
		config.Repositories[i].Tags = NormalizeTags(config.Repositories[i].Tags)
	}
	config.Integrations = normalizeIntegrations(config.Integrations)
	if err := config.validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (config Config) validate() error {
	if config.Version != configVersion {
		return fmt.Errorf("unsupported workspace config version %d: expected %d", config.Version, configVersion)
	}
	if !validName.MatchString(config.Name) {
		return fmt.Errorf("invalid workspace name %q in config.toml", config.Name)
	}
	seen := make(map[string]bool)
	for _, repo := range config.Repositories {
		if strings.TrimSpace(repo.Name) == "" || !filepath.IsLocal(repo.Path) || path.Clean(repo.Path) == "." || strings.Contains(repo.Path, "\\") {
			return fmt.Errorf("invalid repository entry: name and workspace-relative path are required")
		}
		key := path.Clean(repo.Path)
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

func encodeConfig(config Config, previous []byte) ([]byte, error) {
	v := viper.New()
	v.SetConfigType("toml")
	if len(previous) > 0 {
		if err := v.ReadConfig(bytes.NewReader(previous)); err != nil {
			return nil, fmt.Errorf("read workspace config: %w", err)
		}
	}
	v.Set("version", config.Version)
	v.Set("name", config.Name)
	repos := make([]map[string]any, 0, len(config.Repositories))
	for _, repo := range config.Repositories {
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
	v.Set("repositories", repos)
	if len(config.Integrations) > 0 || v.IsSet("integrations") {
		v.Set("integrations", append([]string{}, config.Integrations...))
	}
	var output bytes.Buffer
	if err := v.WriteConfigTo(&output); err != nil {
		return nil, fmt.Errorf("encode workspace config: %w", err)
	}
	return output.Bytes(), nil
}
