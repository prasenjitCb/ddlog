package config

import (
	"errors"
	"os"
	"time"
)

var (
	ErrMissingDatadogAPIKey = errors.New("datadog API key is required (set DD_API_KEY)")
	ErrMissingDatadogAppKey = errors.New("datadog APP key is required (set DD_APP_KEY)")
)

// LoadFromEnv loads configuration from environment variables
func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		Datadog: DatadogConfig{
			APIKey: os.Getenv("DD_API_KEY"),
			AppKey: os.Getenv("DD_APP_KEY"),
			Site:   os.Getenv("DD_SITE"),
		},
		Anthropic: AnthropicConfig{
			APIKey:     os.Getenv("ANTHROPIC_API_KEY"),
			Model:      os.Getenv("ANTHROPIC_MODEL"),
			UseBedrock: os.Getenv("USE_BEDROCK") == "true",
			AWSProfile: os.Getenv("AWS_PROFILE"),
			AWSRegion:  os.Getenv("AWS_REGION"),
		},
		Cache: CacheConfig{
			Dir:     os.Getenv("DDLOG_CACHE_DIR"),
			Enabled: true,
		},
	}

	// Parse TTL from env if provided
	if ttlStr := os.Getenv("DDLOG_CACHE_TTL"); ttlStr != "" {
		if ttl, err := time.ParseDuration(ttlStr); err == nil {
			cfg.Cache.TTL = ttl
		}
	}

	// Set defaults
	cfg.SetDefaults()

	return cfg, nil
}

// GetCacheDir returns the cache directory, creating it if necessary
func GetCacheDir() (string, error) {
	if dir := os.Getenv("DDLOG_CACHE_DIR"); dir != "" {
		return dir, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	cacheDir := homeDir + "/.cache/ddlog"
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", err
	}

	return cacheDir, nil
}
