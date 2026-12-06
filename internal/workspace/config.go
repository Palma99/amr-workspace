package workspace

import (
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
)

const configVersion = 1

type Config struct {
	Version      int          `mapstructure:"version"`
	Name         string       `mapstructure:"name"`
	Repositories []Repository `mapstructure:"repositories"`
}

type Repository struct {
	Name        string `mapstructure:"name"`
	Path        string `mapstructure:"path"`
	URL         string `mapstructure:"url"`
	Description string `mapstructure:"description"`
	Type        string `mapstructure:"type"`
	Target      string `mapstructure:"target"`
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
		seen[key] = true
	}
	return nil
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
		repos = append(repos, entry)
	}
	v.Set("repositories", repos)
	var output bytes.Buffer
	if err := v.WriteConfigTo(&output); err != nil {
		return nil, fmt.Errorf("encode workspace config: %w", err)
	}
	return output.Bytes(), nil
}
