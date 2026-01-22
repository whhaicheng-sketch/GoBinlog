// Package config provides configuration management for GoBinlog.
package config

import "time"

// Config is the main configuration structure.
type Config struct {
	Thresholds ThresholdConfig `yaml:"thresholds"`
	Speed      SpeedConfig     `yaml:"speed"`
	Output     OutputConfig    `yaml:"output"`
	Web        WebConfig       `yaml:"web"`
}

// ThresholdConfig holds threshold configuration for transaction detection.
type ThresholdConfig struct {
	// LongTransaction is the duration threshold for long transactions (e.g., 60s, 5m).
	LongTransaction time.Duration `yaml:"longTransaction"`

	// LargeTransactionRows is the row count threshold for large transactions.
	LargeTransactionRows uint64 `yaml:"largeTransactionRows"`

	// LargeTransactionSize is the size threshold for large transactions in bytes (e.g., 10MB, 1GB).
	LargeTransactionSize uint64 `yaml:"largeTransactionSize"`
}

// SpeedConfig holds configuration for speed analysis.
type SpeedConfig struct {
	// WindowSize is the time window for segmentation (e.g., 1m, 5m).
	WindowSize time.Duration `yaml:"windowSize"`

	// PeakThreshold is the multiplier for peak detection (relative to average).
	PeakThreshold float64 `yaml:"peakThreshold"`
}

// OutputConfig holds configuration for report output.
type OutputConfig struct {
	// Format is the output format: "text", "json", or "markdown".
	Format string `yaml:"format"`

	// Color enables colored terminal output.
	Color bool `yaml:"color"`
}

// WebConfig holds configuration for the web dashboard.
type WebConfig struct {
	// Port is the listening port (e.g., 8080).
	Port int `yaml:"port"`

	// Host is the listening address (e.g., "0.0.0.0").
	Host string `yaml:"host"`
}
