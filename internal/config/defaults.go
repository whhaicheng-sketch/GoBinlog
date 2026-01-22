// Package config provides configuration management for GoBinlog.
package config

import "time"

// Defaults returns the default configuration.
func Defaults() *Config {
	return &Config{
		Thresholds: ThresholdConfig{
			LongTransaction:    60 * time.Second, // 60 seconds
			LargeTransactionRows: 10000,          // 10,000 rows
			LargeTransactionSize: 10 * 1024 * 1024, // 10MB
		},
		Speed: SpeedConfig{
			WindowSize:    1 * time.Minute, // 1 minute
			PeakThreshold: 3.0,             // 3x average
		},
		Output: OutputConfig{
			Format: "text",
			Color:  true,
		},
		Web: WebConfig{
			Port: 8080,
			Host: "0.0.0.0",
		},
	}
}
