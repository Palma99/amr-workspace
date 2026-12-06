package workspace

import (
	"fmt"
	"path/filepath"

	"github.com/spf13/viper"
)

const configVersion = 1

type Config struct {
	Version int    `mapstructure:"version"`
	Name    string `mapstructure:"name"`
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
	if config.Version != configVersion {
		return Config{}, fmt.Errorf("unsupported workspace config version %d: expected %d", config.Version, configVersion)
	}
	if !validName.MatchString(config.Name) {
		return Config{}, fmt.Errorf("invalid workspace name %q in config.toml", config.Name)
	}
	return config, nil
}

func writeConfig(root, name string) error {
	v := viper.New()
	v.SetConfigType("toml")
	v.Set("version", configVersion)
	v.Set("name", name)
	if err := v.SafeWriteConfigAs(filepath.Join(root, "config.toml")); err != nil {
		return fmt.Errorf("write workspace config: %w", err)
	}
	return nil
}
