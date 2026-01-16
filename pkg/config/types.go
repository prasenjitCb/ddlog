package config

import "time"

// Config holds the complete configuration for the ddlog CLI tool
type Config struct {
	Datadog   DatadogConfig   `yaml:"datadog"`
	Anthropic AnthropicConfig `yaml:"anthropic"`
	Cache     CacheConfig     `yaml:"cache"`
	Verbose   bool            `yaml:"verbose"`
}

// DatadogConfig holds Datadog API configuration
type DatadogConfig struct {
	APIKey string `yaml:"api_key" env:"DD_API_KEY"`
	AppKey string `yaml:"app_key" env:"DD_APP_KEY"`
	Site   string `yaml:"site" env:"DD_SITE"`
}

// AnthropicConfig holds Claude/Anthropic API configuration
type AnthropicConfig struct {
	APIKey     string `yaml:"api_key" env:"ANTHROPIC_API_KEY"`
	Model      string `yaml:"model" env:"ANTHROPIC_MODEL"`
	UseBedrock bool   `yaml:"use_bedrock" env:"USE_BEDROCK"`
	AWSProfile string `yaml:"aws_profile" env:"AWS_PROFILE"`
	AWSRegion  string `yaml:"aws_region" env:"AWS_REGION"`
}

// CacheConfig holds caching configuration
type CacheConfig struct {
	Dir     string        `yaml:"dir"`
	TTL     time.Duration `yaml:"ttl"`
	MaxSize int64         `yaml:"max_size"` // in bytes
	Enabled bool          `yaml:"enabled"`
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	if c.Datadog.APIKey == "" {
		return ErrMissingDatadogAPIKey
	}
	if c.Datadog.AppKey == "" {
		return ErrMissingDatadogAppKey
	}
	// Anthropic API key is optional - only required for analyze command
	return nil
}

// SetDefaults sets default values for optional configuration
func (c *Config) SetDefaults() {
	if c.Datadog.Site == "" {
		c.Datadog.Site = "datadoghq.com"
	}
	if c.Anthropic.Model == "" {
		if c.Anthropic.UseBedrock {
			// Use Claude Sonnet 4.5 for Bedrock (latest available model)
			c.Anthropic.Model = "us.anthropic.claude-sonnet-4-5-20250929-v1:0"
		} else {
			c.Anthropic.Model = "claude-sonnet-4-5-20250929-v1:0"
		}
	}
	if c.Anthropic.AWSRegion == "" {
		c.Anthropic.AWSRegion = "us-east-1"
	}
	if c.Cache.Dir == "" {
		// Will be set to user's home directory + .cache/ddlog
		c.Cache.Dir = ""
	}
	if c.Cache.TTL == 0 {
		c.Cache.TTL = 1 * time.Hour
	}
	if c.Cache.MaxSize == 0 {
		c.Cache.MaxSize = 1024 * 1024 * 1024 // 1GB
	}
	c.Cache.Enabled = true
}
