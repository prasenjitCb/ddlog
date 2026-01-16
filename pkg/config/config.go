package config

import (
	"fmt"
	"os"

	"github.com/spf13/viper"
)

var globalConfig *Config

// Load loads configuration from environment variables and config file
// Priority: CLI flags > Environment variables > Config file > Defaults
func Load() (*Config, error) {
	// Start with environment variables
	cfg, err := LoadFromEnv()
	if err != nil {
		return nil, fmt.Errorf("failed to load config from environment: %w", err)
	}

	// Try to load from config file if it exists (ignore errors)
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("$HOME/.config/ddlog")
	viper.AddConfigPath(".")

	// Try to read config file, but don't fail if it doesn't exist
	_ = viper.ReadInConfig()

	// Set defaults for any missing values
	cfg.SetDefaults()

	// Set global config
	globalConfig = cfg

	return cfg, nil
}

// Get returns the global configuration
func Get() *Config {
	if globalConfig == nil {
		// Try to load if not already loaded
		cfg, err := Load()
		if err != nil {
			// Return empty config with defaults
			cfg = &Config{}
			cfg.SetDefaults()
			return cfg
		}
		return cfg
	}
	return globalConfig
}

// Set sets the global configuration
func Set(cfg *Config) {
	globalConfig = cfg
}

// MustLoad loads configuration and panics if it fails
func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading configuration: %v\n", err)
		os.Exit(1)
	}
	return cfg
}
