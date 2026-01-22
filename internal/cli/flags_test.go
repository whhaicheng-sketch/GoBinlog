// Package cli provides command-line interface functionality.
package cli

import (
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
)

// TestParseFlags tests command-line flag parsing.
func TestParseFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want *config.Flags
	}{
		{
			name: "default flags",
			args: []string{"gobinlog", "analyze"},
			want: &config.Flags{
				File:                      "",
				Directory:                 "",
				Recursive:                 false,
				LongTransactionThreshold:  nil,
				LargeTransactionRows:      nil,
				LargeTransactionSize:      nil,
				OutputFormat:              "",
				OutputPath:                "",
				ConfigPath:                "",
			},
		},
		{
			name: "with file flag",
			args: []string{"gobinlog", "analyze", "-f", "/path/to/binlog.000001"},
			want: &config.Flags{
				File: "/path/to/binlog.000001",
			},
		},
		{
			name: "with file long form",
			args: []string{"gobinlog", "analyze", "--file", "/path/to/binlog.000002"},
			want: &config.Flags{
				File: "/path/to/binlog.000002",
			},
		},
		{
			name: "with directory flag",
			args: []string{"gobinlog", "analyze", "-d", "/var/lib/mysql"},
			want: &config.Flags{
				Directory: "/var/lib/mysql",
			},
		},
		{
			name: "with long transaction threshold",
			args: []string{"gobinlog", "analyze", "--long-transaction-threshold", "2m"},
			want: &config.Flags{
				LongTransactionThreshold: func() *time.Duration {
					d := 2 * time.Minute
					return &d
				}(),
			},
		},
		{
			name: "with large transaction rows",
			args: []string{"gobinlog", "analyze", "--large-transaction-rows", "20000"},
			want: &config.Flags{
				LargeTransactionRows: func() *uint64 {
					v := uint64(20000)
					return &v
				}(),
			},
		},
		{
			name: "with large transaction size",
			args: []string{"gobinlog", "analyze", "--large-transaction-size", "20MB"},
			want: &config.Flags{
				LargeTransactionSize: func() *uint64 {
					v := uint64(20 * 1024 * 1024)
					return &v
				}(),
			},
		},
		{
			name: "with output format json",
			args: []string{"gobinlog", "analyze", "--output-format", "json"},
			want: &config.Flags{
				OutputFormat: "json",
			},
		},
		{
			name: "with output path",
			args: []string{"gobinlog", "analyze", "-o", "report.json"},
			want: &config.Flags{
				OutputPath: "report.json",
			},
		},
		{
			name: "with config path",
			args: []string{"gobinlog", "analyze", "-c", "/custom/config.yaml"},
			want: &config.Flags{
				ConfigPath: "/custom/config.yaml",
			},
		},
		{
			name: "with recursive flag",
			args: []string{"gobinlog", "analyze", "-r"},
			want: &config.Flags{
				Recursive: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseFlags(tt.args)
			if err != nil {
				t.Errorf("ParseFlags() error = %v", err)
				return
			}

			// Compare fields that were set
			if tt.want.File != "" && got.File != tt.want.File {
				t.Errorf("File = %s, want %s", got.File, tt.want.File)
			}
			if tt.want.Directory != "" && got.Directory != tt.want.Directory {
				t.Errorf("Directory = %s, want %s", got.Directory, tt.want.Directory)
			}
			if tt.want.OutputFormat != "" && got.OutputFormat != tt.want.OutputFormat {
				t.Errorf("OutputFormat = %s, want %s", got.OutputFormat, tt.want.OutputFormat)
			}
			if tt.want.OutputPath != "" && got.OutputPath != tt.want.OutputPath {
				t.Errorf("OutputPath = %s, want %s", got.OutputPath, tt.want.OutputPath)
			}
			if tt.want.ConfigPath != "" && got.ConfigPath != tt.want.ConfigPath {
				t.Errorf("ConfigPath = %s, want %s", got.ConfigPath, tt.want.ConfigPath)
			}
			if tt.want.Recursive && !got.Recursive {
				t.Errorf("Recursive = true, want false")
			}
			if tt.want.LongTransactionThreshold != nil && got.LongTransactionThreshold == nil {
				t.Error("LongTransactionThreshold should be set")
			}
			if tt.want.LargeTransactionRows != nil && got.LargeTransactionRows == nil {
				t.Error("LargeTransactionRows should be set")
			}
			if tt.want.LargeTransactionSize != nil && got.LargeTransactionSize == nil {
				t.Error("LargeTransactionSize should be set")
			}
		})
	}
}

// TestMergeFlags tests config merging with flags.
func TestMergeFlags(t *testing.T) {
	duration := 60 * time.Second
	rows := uint64(20000)

	tests := []struct {
		name  string
		cfg   *config.Config
		flags *config.Flags
		check func(*testing.T, *config.Config)
	}{
		{
			name: "no flags to merge",
			cfg:  &config.Config{},
			flags: &config.Flags{},
			check: func(t *testing.T, cfg *config.Config) {
				// No changes expected
			},
		},
		{
			name: "merge output format",
			cfg:  &config.Config{},
			flags: &config.Flags{
				OutputFormat: "json",
			},
			check: func(t *testing.T, cfg *config.Config) {
				if cfg.Output.Format != "json" {
					t.Errorf("Output.Format = %s, want json", cfg.Output.Format)
				}
			},
		},
		{
			name: "merge threshold overrides",
			cfg: &config.Config{
				Thresholds: config.ThresholdConfig{
					LongTransaction:    90 * time.Second,
					LargeTransactionRows: 5000,
					LargeTransactionSize: 5 * 1024 * 1024,
				},
			},
			flags: &config.Flags{
				LongTransactionThreshold: &duration,
				LargeTransactionRows:     &rows,
				LargeTransactionSize:     func() *uint64 {
					v := uint64(15 * 1024 * 1024)
					return &v
				}(),
			},
			check: func(t *testing.T, cfg *config.Config) {
				if cfg.Thresholds.LongTransaction != 60*time.Second {
					t.Errorf("LongTransaction = %v, want 60s", cfg.Thresholds.LongTransaction)
				}
				if cfg.Thresholds.LargeTransactionRows != 20000 {
					t.Errorf("LargeTransactionRows = %d, want 20000", cfg.Thresholds.LargeTransactionRows)
				}
				if cfg.Thresholds.LargeTransactionSize != 15*1024*1024 {
					t.Errorf("LargeTransactionSize = %d, want 15728640", cfg.Thresholds.LargeTransactionSize)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.cfg.MergeFlags(tt.flags)
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}
