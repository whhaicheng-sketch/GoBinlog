// Package converter provides report format conversion functionality.
package converter

import (
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
)

// TestConverterInterface tests the Converter interface.
func TestConverterInterface(t *testing.T) {
	now := time.Now()

	// Create a sample analysis result
	result := &analyzer.AnalysisResult{
		File: analyzer.FileInfo{
			Path:       "/var/lib/mysql/binlog.000001",
			Size:       1024 * 1024, // 1MB
			StartTime:  now.Add(-time.Hour),
			EndTime:    now,
			EventCount: 1000,
		},
		Transactions: analyzer.TransactionAnalysis{
			LongTransactions: []analyzer.LongTransaction{
				{BeginPosition: 1000, Duration: 2 * time.Minute, Rows: 500, Size: 512 * 1024},
			},
			LargeTransactions: []analyzer.LargeTransaction{
				{BeginPosition: 2000, Rows: 15000, Size: 10 * 1024 * 1024, Reason: "rows"},
			},
		},
		Tables: []analyzer.TableStatistic{
			{Table: "db.users", TotalSize: 512 * 1024, EventCount: 500, TotalRows: 10000},
			{Table: "db.orders", TotalSize: 256 * 1024, EventCount: 300, TotalRows: 5000},
		},
		Speed: analyzer.SpeedAnalysis{
			Overall: analyzer.OverallSpeed{
				BytesPerSecond:  284.4,
				EventsPerSecond: 0.28,
				Duration:        time.Hour,
			},
		},
		Summary: analyzer.Summary{
			HasWarnings:  true,
			WarningCount: 2,
		},
	}

	tests := []struct {
		name    string
		format  Format
		wantErr bool
	}{
		{
			name:    "text format",
			format:  FormatText,
			wantErr: false,
		},
		{
			name:    "json format",
			format:  FormatJSON,
			wantErr: false,
		},
		{
			name:    "markdown format",
			format:  FormatMarkdown,
			wantErr: false,
		},
		{
			name:    "invalid format",
			format:  Format("unknown"),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := NewConverter(tt.format)
			if tt.wantErr {
				if err == nil {
					t.Error("NewConverter() expected error but got nil")
				}
				return
			}

			if err != nil {
				t.Errorf("NewConverter() unexpected error: %v", err)
				return
			}

			// Test Convert
			output, err := c.Convert(result)
			if err != nil {
				t.Errorf("Convert() error = %v", err)
			}

			if len(output) == 0 {
				t.Error("Convert() returned empty output")
			}

			// Verify output contains expected content
			outputStr := string(output)
			if tt.format == FormatText || tt.format == FormatMarkdown {
				// Should contain file path or table names
				if result.File.Path != "" && !contains(outputStr, result.File.Path) {
					// Table name should be present
					found := false
					for _, tbl := range result.Tables {
						if contains(outputStr, tbl.Table) {
							found = true
							break
						}
					}
					if !found {
						t.Error("Output should contain identifying information")
					}
				}
			}

			if tt.format == FormatJSON {
				// Should be valid JSON
				if !contains(outputStr, "{") || !contains(outputStr, "}") {
					t.Error("JSON output should contain braces")
				}
			}

			if tt.format == FormatMarkdown {
				// Should contain markdown headers
				if !contains(outputStr, "#") {
					t.Error("Markdown output should contain headers")
				}
			}
		})
	}
}

// TestTextConverter tests text format conversion.
func TestTextConverter(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name       string
		result     *analyzer.AnalysisResult
		color      bool
		wantHeader bool
	}{
		{
			name: "result with warnings",
			result: &analyzer.AnalysisResult{
				File: analyzer.FileInfo{
					Path:       "mysql-bin.000001",
					Size:       256 * 1024 * 1024,
					StartTime:  now.Add(-2 * time.Hour),
					EndTime:    now,
					EventCount: 5000,
				},
				Transactions: analyzer.TransactionAnalysis{
					LongTransactions: []analyzer.LongTransaction{
						{BeginPosition: 1000, Duration: 5 * time.Minute, Rows: 1000, Size: 1024 * 1024},
					},
				},
				Summary: analyzer.Summary{
					HasWarnings:  true,
					WarningCount: 1,
				},
			},
			color:      false,
			wantHeader: true,
		},
		{
			name: "result without warnings",
			result: &analyzer.AnalysisResult{
				File: analyzer.FileInfo{
					Path:      "mysql-bin.000002",
					Size:      1024,
					EventCount: 10,
				},
				Transactions: analyzer.TransactionAnalysis{},
				Summary:      analyzer.Summary{HasWarnings: false},
			},
			color:      false,
			wantHeader: true,
		},
		{
			name:   "nil result",
			result: nil,
			color:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &TextConverter{ColorOutput: tt.color}

			output, err := c.Convert(tt.result)
			if tt.result == nil {
				if err == nil {
					t.Error("Expected error for nil result")
				}
				return
			}

			if err != nil {
				t.Errorf("Convert() error = %v", err)
				return
			}

			if len(output) == 0 {
				t.Error("Convert() returned empty output")
			}

			if tt.wantHeader {
				outputStr := string(output)
				// Should contain report title
				if !contains(outputStr, "GoBinlog") && !contains(outputStr, "Analysis") {
					t.Error("Output should contain report header")
				}
			}
		})
	}
}

// TestJSONConverter tests JSON format conversion.
func TestJSONConverter(t *testing.T) {
	tests := []struct {
		name    string
		result  *analyzer.AnalysisResult
		indent  bool
	}{
		{
			name: "with indent",
			result: &analyzer.AnalysisResult{
				File: analyzer.FileInfo{
					Path:      "test.binlog",
					Size:      2048,
					EventCount: 100,
				},
			},
			indent: true,
		},
		{
			name: "without indent",
			result: &analyzer.AnalysisResult{
				File: analyzer.FileInfo{
					Path: "test.binlog",
				},
			},
			indent: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &JSONConverter{Indent: tt.indent}

			output, err := c.Convert(tt.result)
			if err != nil {
				t.Errorf("Convert() error = %v", err)
				return
			}

			if len(output) == 0 {
				t.Error("Convert() returned empty output")
			}

			// Verify valid JSON
			if !contains(string(output), "{") {
				t.Error("JSON output should contain opening brace")
			}
		})
	}
}

// TestMarkdownConverter tests Markdown format conversion.
func TestMarkdownConverter(t *testing.T) {
	tests := []struct {
		name   string
		result *analyzer.AnalysisResult
	}{
		{
			name: "complete result",
			result: &analyzer.AnalysisResult{
				File: analyzer.FileInfo{
					Path:       "mysql-bin.000123",
					Size:       50 * 1024 * 1024,
					StartTime:  time.Now(),
					EndTime:    time.Now().Add(time.Hour),
					EventCount: 10000,
				},
				Transactions: analyzer.TransactionAnalysis{
					LongTransactions: []analyzer.LongTransaction{
						{BeginPosition: 5000, Duration: 3 * time.Minute, Rows: 2000, Size: 5 * 1024 * 1024},
					},
					LargeTransactions: []analyzer.LargeTransaction{
						{BeginPosition: 8000, Rows: 25000, Size: 20 * 1024 * 1024, Reason: "both"},
					},
				},
				Tables: []analyzer.TableStatistic{
					{Table: "production.users", TotalSize: 25 * 1024 * 1024, EventCount: 5000, TotalRows: 100000},
				},
				Speed: analyzer.SpeedAnalysis{
					Overall: analyzer.OverallSpeed{
						BytesPerSecond:  13888.88,
						EventsPerSecond: 2.78,
						Duration:        time.Hour,
					},
				},
				Summary: analyzer.Summary{
					HasWarnings:  true,
					WarningCount: 2,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &MarkdownConverter{}

			output, err := c.Convert(tt.result)
			if err != nil {
				t.Errorf("Convert() error = %v", err)
				return
			}

			if len(output) == 0 {
				t.Error("Convert() returned empty output")
			}

			outputStr := string(output)
			// Should contain markdown headers
			if !contains(outputStr, "#") {
				t.Error("Markdown output should contain headers")
			}

			// Should contain table markers
			if !contains(outputStr, "|") {
				t.Error("Markdown output should contain table markers")
			}
		})
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
