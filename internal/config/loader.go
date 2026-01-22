// Package config provides configuration management for GoBinlog.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// Flags represents command-line flag values.
// Pointer types are used to distinguish between "not provided" and "provided with zero value".
type Flags struct {
	// File specifies a single binlog file to analyze.
	File string

	// Directory specifies a directory for batch processing.
	Directory string

	// Recursive enables recursive directory scanning.
	Recursive bool

	// LongTransactionThreshold overrides the long transaction threshold.
	LongTransactionThreshold *time.Duration

	// LargeTransactionRows overrides the large transaction row threshold.
	LargeTransactionRows *uint64

	// LargeTransactionSize overrides the large transaction size threshold.
	LargeTransactionSize *uint64

	// OutputFormat overrides the output format (text, json, markdown).
	OutputFormat string

	// OutputPath specifies the output file path (default: stdout).
	OutputPath string

	// ConfigPath specifies the configuration file path (default: ~/.gobinlog.yaml).
	ConfigPath string
}

// Load loads configuration from the specified path.
// If the file doesn't exist, an error is returned.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", path, err)
	}

	cfg := Defaults()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}

	return cfg, nil
}

// LoadDefault loads the configuration from ~/.gobinlog.yaml.
// If the file doesn't exist, returns the default configuration without error.
func LoadDefault() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("failed to get home directory: %w", err)
	}

	path := filepath.Join(home, ".gobinlog.yaml")

	// If file doesn't exist, return default config
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Defaults(), nil
	}

	return Load(path)
}

// MergeFlags merges command-line flags into the configuration.
// Command-line flags take precedence over configuration file values.
func (c *Config) MergeFlags(flags *Flags) *Config {
	merged := *c // Copy the config

	// Merge threshold configurations
	if flags.LongTransactionThreshold != nil {
		merged.Thresholds.LongTransaction = *flags.LongTransactionThreshold
	}
	if flags.LargeTransactionRows != nil {
		merged.Thresholds.LargeTransactionRows = *flags.LargeTransactionRows
	}
	if flags.LargeTransactionSize != nil {
		merged.Thresholds.LargeTransactionSize = *flags.LargeTransactionSize
	}

	// Merge output configuration
	if flags.OutputFormat != "" {
		merged.Output.Format = flags.OutputFormat
	}

	return &merged
}
