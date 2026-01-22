// Package analyzer provides binlog analysis functionality.
package analyzer

import (
	"testing"
	"time"
)

// TestAnalysisResult tests the AnalysisResult struct.
func TestAnalysisResult(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name  string
		result AnalysisResult
	}{
		{
			name: "complete result",
			result: AnalysisResult{
				File: FileInfo{
					Path:       "/path/to/binlog.000001",
					Size:       1024000,
					StartTime:  now,
					EndTime:    now.Add(time.Hour),
					EventCount: 1000,
				},
				Transactions: TransactionAnalysis{
					LongTransactions: []LongTransaction{
						{BeginPosition: 100, Duration: 2 * time.Minute},
					},
					LargeTransactions: []LargeTransaction{
						{BeginPosition: 500, Rows: 15000, Size: 15 * 1024 * 1024, Reason: "rows"},
					},
				},
				Tables: []TableStatistic{
					{Table: "db.users", TotalSize: 512000, EventCount: 500, TotalRows: 10000},
				},
				Speed: SpeedAnalysis{
					Overall: OverallSpeed{
						BytesPerSecond:  284.4,
						EventsPerSecond: 0.28,
						Duration:        time.Hour,
					},
				},
				Summary: Summary{
					HasWarnings:  true,
					WarningCount: 2,
					Warnings:     []string{"Long transaction found", "Large transaction found"},
				},
			},
		},
		{
			name: "empty result",
			result: AnalysisResult{
				File:         FileInfo{},
				Transactions: TransactionAnalysis{},
				Tables:       []TableStatistic{},
				Speed:        SpeedAnalysis{},
				Summary:      Summary{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Verify file info
			if tt.result.File.Path == "" && tt.name == "complete result" {
				t.Error("File path should not be empty")
			}

			// Verify warning count
			if tt.result.Summary.HasWarnings && tt.result.Summary.WarningCount == 0 {
				t.Error("Warning count should be > 0 when HasWarnings is true")
			}
		})
	}
}

// TestFileInfo tests the FileInfo struct.
func TestFileInfo(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name string
		info FileInfo
	}{
		{
			name: "valid file info",
			info: FileInfo{
				Path:       "/var/lib/mysql/binlog.000123",
				Size:       256 * 1024 * 1024, // 256MB
				StartTime:  now.Add(-2 * time.Hour),
				EndTime:    now,
				EventCount: 50000,
			},
		},
		{
			name: "zero values",
			info: FileInfo{
				Path:       "",
				Size:       0,
				StartTime:  time.Time{},
				EndTime:    time.Time{},
				EventCount: 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.info.Size > 0 && tt.info.Path == "" {
				t.Error("Path should not be empty when Size > 0")
			}
			if tt.info.EventCount > 0 && tt.info.StartTime.IsZero() {
				t.Error("StartTime should be set when EventCount > 0")
			}
		})
	}
}

// TestSummary tests the Summary struct.
func TestSummary(t *testing.T) {
	tests := []struct {
		name    string
		summary Summary
		wantOK  bool
	}{
		{
			name: "summary with warnings",
			summary: Summary{
				HasWarnings:  true,
				WarningCount: 3,
				Warnings:     []string{"Warning 1", "Warning 2", "Warning 3"},
			},
			wantOK: true,
		},
		{
			name: "summary without warnings",
			summary: Summary{
				HasWarnings:  false,
				WarningCount: 0,
				Warnings:     nil,
			},
			wantOK: true,
		},
		{
			name: "inconsistent state - has warnings but count is 0",
			summary: Summary{
				HasWarnings:  true,
				WarningCount: 0,
				Warnings:     []string{"Warning"},
			},
			wantOK: false,
		},
		{
			name: "inconsistent state - no warnings but count > 0",
			summary: Summary{
				HasWarnings:  false,
				WarningCount: 5,
				Warnings:     []string{"Warning 1", "Warning 2"},
			},
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isValid := true

			// Check consistency
			if tt.summary.HasWarnings && tt.summary.WarningCount == 0 {
				isValid = false
			}
			if !tt.summary.HasWarnings && tt.summary.WarningCount > 0 {
				isValid = false
			}
			if tt.summary.WarningCount > 0 && len(tt.summary.Warnings) == 0 {
				isValid = false
			}

			if (isValid != tt.wantOK) && tt.name != "inconsistent state" {
				t.Errorf("Summary validation failed")
			}
		})
	}
}

// TestSpeedAnalysis tests SpeedAnalysis struct.
func TestSpeedAnalysis(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name  string
		speed SpeedAnalysis
	}{
		{
			name: "complete speed analysis",
			speed: SpeedAnalysis{
				Overall: OverallSpeed{
					BytesPerSecond:  1024,
					EventsPerSecond: 10,
					Duration:        time.Hour,
				},
				Segments: []SpeedSegment{
					{
						StartTime:       now,
						EndTime:         now.Add(time.Minute),
						BytesPerSecond:  1000,
						EventsPerSecond: 8,
					},
				},
				Peaks: []SpeedPeak{
					{
						Time:            now.Add(30 * time.Second),
						BytesPerSecond:  5000,
						EventsPerSecond: 50,
						IsAnomaly:       true,
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.speed.Overall.BytesPerSecond == 0 && tt.name == "complete speed analysis" {
				t.Error("Overall speed should be calculated")
			}
		})
	}
}
