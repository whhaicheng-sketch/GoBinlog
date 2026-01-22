// Package analyzer provides binlog analysis functionality.
package analyzer

import (
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

// TestTableStatistic tests the TableStatistic struct.
func TestTableStatistic(t *testing.T) {
	tests := []struct {
		name string
		stat TableStatistic
	}{
		{
			name: "valid table statistic",
			stat: TableStatistic{
				Table:      "production.users",
				TotalSize:  50 * 1024 * 1024, // 50MB
				EventCount: 5000,
				TotalRows:  100000,
			},
		},
		{
			name: "empty table name",
			stat: TableStatistic{
				Table:      "",
				TotalSize:  0,
				EventCount: 0,
				TotalRows:  0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.stat.TotalSize > 0 && tt.stat.Table == "" {
				t.Error("Table name should not be empty when TotalSize > 0")
			}
		})
	}
}

// TestAnalyzePerTableStatistics tests per-table statistics.
func TestAnalyzePerTableStatistics(t *testing.T) {
	tests := []struct {
		name        string
		events      []parser.Event
		wantCount   int
		wantTop     string // Table with most data
		wantTopSize uint64
	}{
		{
			name:      "no events",
			events:    []parser.Event{},
			wantCount: 0,
		},
		{
			name: "single table",
			events: []parser.Event{
				{Database: "db1", Table: "users", Size: 1024, RowsAffected: 10},
				{Database: "db1", Table: "users", Size: 2048, RowsAffected: 20},
			},
			wantCount:   1,
			wantTop:     "db1.users",
			wantTopSize: 3072,
		},
		{
			name: "multiple tables",
			events: []parser.Event{
				{Database: "db1", Table: "users", Size: 5000, RowsAffected: 100},
				{Database: "db1", Table: "orders", Size: 3000, RowsAffected: 50},
				{Database: "db2", Table: "products", Size: 8000, RowsAffected: 200},
			},
			wantCount:   3,
			wantTop:     "db2.products",
			wantTopSize: 8000,
		},
		{
			name: "same table different databases",
			events: []parser.Event{
				{Database: "db1", Table: "users", Size: 1000, RowsAffected: 10},
				{Database: "db2", Table: "users", Size: 2000, RowsAffected: 20},
			},
			wantCount:   2,
			wantTop:     "db2.users",
			wantTopSize: 2000,
		},
		{
			name: "events without table",
			events: []parser.Event{
				{Database: "", Table: "", Size: 100, RowsAffected: 0},
				{Database: "db1", Table: "users", Size: 1000, RowsAffected: 10},
			},
			wantCount:   1, // Only the event with a table
			wantTop:     "db1.users",
			wantTopSize: 1000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAnalyzer(Config{})
			got := a.AnalyzePerTableStatistics(tt.events)

			if len(got) != tt.wantCount {
				t.Errorf("AnalyzePerTableStatistics() count = %d, want %d", len(got), tt.wantCount)
			}

			// Verify sorted by TotalSize descending
			for i := 1; i < len(got); i++ {
				if got[i-1].TotalSize < got[i].TotalSize {
					t.Errorf("Results not sorted by TotalSize descending")
				}
			}

			// Verify top table
			if len(got) > 0 && got[0].Table != tt.wantTop {
				t.Errorf("Top table = %s, want %s", got[0].Table, tt.wantTop)
			}
			if len(got) > 0 && got[0].TotalSize != tt.wantTopSize {
				t.Errorf("Top size = %d, want %d", got[0].TotalSize, tt.wantTopSize)
			}
		})
	}
}

// TestAnalyzeSpeed tests speed analysis functionality.
func TestAnalyzeSpeed(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name          string
		events        []parser.Event
		windowSize    time.Duration
		peakThreshold float64
		wantSegments  int
	}{
		{
			name:          "no events",
			events:        []parser.Event{},
			windowSize:    time.Minute,
			peakThreshold: 3.0,
			wantSegments:  0,
		},
		{
			name: "single event",
			events: []parser.Event{
				{Timestamp: now, Size: 1024},
			},
			windowSize:    time.Minute,
			peakThreshold: 3.0,
			wantSegments:  0, // No segments with single event
		},
		{
			name: "events over 2 minutes",
			events: func() []parser.Event {
				var evs []parser.Event
				baseTime := now
				// Minute 1: 100 events, 1MB total
				for i := 0; i < 100; i++ {
					evs = append(evs, parser.Event{
						Timestamp: baseTime.Add(time.Duration(i) * time.Second),
						Size:      10 * 1024, // 10KB each
					})
				}
				// Minute 2: 50 events, 500KB total
				for i := 0; i < 50; i++ {
					evs = append(evs, parser.Event{
						Timestamp: baseTime.Add(time.Minute + time.Duration(i)*time.Second),
						Size:      10 * 1024,
					})
				}
				return evs
			}(),
			windowSize:    time.Minute,
			peakThreshold: 3.0,
			wantSegments:  2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAnalyzer(Config{})
			got, err := a.AnalyzeSpeed(tt.events, tt.windowSize, tt.peakThreshold)

			if err != nil {
				t.Errorf("AnalyzeSpeed() error = %v", err)
			}

			if got == nil {
				t.Error("AnalyzeSpeed() returned nil")
			}

			if got != nil && tt.wantSegments > 0 && len(got.Segments) == 0 {
				t.Errorf("AnalyzeSpeed() returned no segments, want at least 1")
			}
		})
	}
}

// TestAnalyzerInterface tests the Analyzer interface methods.
func TestAnalyzerInterface(t *testing.T) {
	now := time.Now()

	a := NewAnalyzer(Config{})

	// Test with empty data
	emptyEvents := []parser.Event{}
	emptyTxs := []parser.Transaction{}

	result, err := a.Analyze(nil, emptyEvents, emptyTxs)
	if err != nil {
		t.Errorf("Analyze() error = %v", err)
	}
	if result == nil {
		t.Error("Analyze() returned nil result")
	}

	// Test with sample data
	events := []parser.Event{
		{Timestamp: now, Size: 1024},
	}
	transactions := []parser.Transaction{
		{BeginTime: now, EndTime: now.Add(time.Minute)},
	}

	result, err = a.Analyze(nil, events, transactions)
	if err != nil {
		t.Errorf("Analyze() error = %v", err)
	}
	if result == nil {
		t.Error("Analyze() returned nil result")
	}
}
