// Package analyzer provides binlog analysis functionality.
package analyzer

import (
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

// TestLongTransaction tests the LongTransaction struct.
func TestLongTransaction(t *testing.T) {
	tests := []struct {
		name  string
		tx    LongTransaction
		valid bool
	}{
		{
			name: "valid long transaction",
			tx: LongTransaction{
				BeginPosition: 12345,
				Duration:      5 * time.Minute,
				Rows:          1000,
				Size:          1024 * 1024, // 1MB
			},
			valid: true,
		},
		{
			name: "zero duration",
			tx: LongTransaction{
				BeginPosition: 100,
				Duration:      0,
				Rows:          0,
				Size:          0,
			},
			valid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.valid && tt.tx.Duration == 0 {
				t.Error("Duration should be > 0 for valid long transaction")
			}
			if tt.valid && tt.tx.BeginPosition == 0 {
				t.Error("BeginPosition should be set")
			}
		})
	}
}

// TestDetectLongTransactions tests long transaction detection.
func TestDetectLongTransactions(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name         string
		transactions []parser.Transaction
		threshold    time.Duration
		wantCount    int
	}{
		{
			name:         "no transactions",
			transactions: []parser.Transaction{},
			threshold:    60 * time.Second,
			wantCount:    0,
		},
		{
			name: "all transactions within threshold",
			transactions: []parser.Transaction{
				{
					BeginTime: now,
					EndTime:   now.Add(30 * time.Second),
				},
				{
					BeginTime: now.Add(time.Minute),
					EndTime:   now.Add(90 * time.Second),
				},
			},
			threshold: 60 * time.Second,
			wantCount: 0,
		},
		{
			name: "one long transaction",
			transactions: []parser.Transaction{
				{
					BeginTime: now,
					EndTime:   now.Add(2 * time.Minute),
				},
				{
					BeginTime: now.Add(3 * time.Minute),
					EndTime:   now.Add(3*time.Minute + 30*time.Second),
				},
			},
			threshold: 60 * time.Second,
			wantCount: 1,
		},
		{
			name: "multiple long transactions",
			transactions: []parser.Transaction{
				{
					BeginTime: now,
					EndTime:   now.Add(90 * time.Second),
				},
				{
					BeginTime: now.Add(2 * time.Minute),
					EndTime:   now.Add(4 * time.Minute),
				},
			},
			threshold: 60 * time.Second,
			wantCount: 2,
		},
		{
			name: "exact threshold (not long)",
			transactions: []parser.Transaction{
				{
					BeginTime: now,
					EndTime:   now.Add(60 * time.Second),
				},
			},
			threshold: 60 * time.Second,
			wantCount: 0,
		},
		{
			name: "just over threshold",
			transactions: []parser.Transaction{
				{
					BeginTime: now,
					EndTime:   now.Add(61 * time.Second),
				},
			},
			threshold: 60 * time.Second,
			wantCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAnalyzer(Config{})
			got := a.DetectLongTransactions(tt.transactions, tt.threshold)

			if len(got) != tt.wantCount {
				t.Errorf("DetectLongTransactions() count = %d, want %d", len(got), tt.wantCount)
			}

			// Verify results are sorted by duration (descending)
			for i := 1; i < len(got); i++ {
				if got[i-1].Duration < got[i].Duration {
					t.Errorf("Results not sorted by duration descending")
				}
			}
		})
	}
}

// TestLargeTransaction tests the LargeTransaction struct.
func TestLargeTransaction(t *testing.T) {
	tests := []struct {
		name   string
		tx     LargeTransaction
		reason string
	}{
		{
			name: "large due to rows",
			tx: LargeTransaction{
				BeginPosition: 1000,
				Rows:          15000,
				Size:          1024,
				Reason:        "rows",
			},
		},
		{
			name: "large due to size",
			tx: LargeTransaction{
				BeginPosition: 2000,
				Rows:          100,
				Size:          20 * 1024 * 1024, // 20MB
				Reason:        "size",
			},
		},
		{
			name: "large due to both",
			tx: LargeTransaction{
				BeginPosition: 3000,
				Rows:          20000,
				Size:          15 * 1024 * 1024, // 15MB
				Reason:        "both",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.tx.Reason != "rows" && tt.tx.Reason != "size" && tt.tx.Reason != "both" {
				t.Errorf("Invalid reason: %s", tt.tx.Reason)
			}
		})
	}
}

// TestDetectLargeTransactions tests large transaction detection.
func TestDetectLargeTransactions(t *testing.T) {
	tests := []struct {
		name          string
		transactions  []parser.Transaction
		rowThreshold  uint64
		sizeThreshold uint64
		wantCount     int
	}{
		{
			name:          "no transactions",
			transactions:  []parser.Transaction{},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     0,
		},
		{
			name: "all transactions within thresholds",
			transactions: []parser.Transaction{
				{TotalRows: 5000, TotalSize: 5 * 1024 * 1024},
				{TotalRows: 8000, TotalSize: 8 * 1024 * 1024},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     0,
		},
		{
			name: "one transaction exceeds row threshold",
			transactions: []parser.Transaction{
				{TotalRows: 15000, TotalSize: 5 * 1024 * 1024, BeginPosition: 100},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     1,
		},
		{
			name: "one transaction exceeds size threshold",
			transactions: []parser.Transaction{
				{TotalRows: 5000, TotalSize: 15 * 1024 * 1024, BeginPosition: 200},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     1,
		},
		{
			name: "both thresholds exceeded",
			transactions: []parser.Transaction{
				{TotalRows: 20000, TotalSize: 20 * 1024 * 1024, BeginPosition: 300},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     1,
		},
		{
			name: "multiple large transactions",
			transactions: []parser.Transaction{
				{TotalRows: 15000, TotalSize: 5 * 1024 * 1024, BeginPosition: 100},
				{TotalRows: 5000, TotalSize: 15 * 1024 * 1024, BeginPosition: 200},
				{TotalRows: 20000, TotalSize: 20 * 1024 * 1024, BeginPosition: 300},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     3,
		},
		{
			name: "exact thresholds (not large)",
			transactions: []parser.Transaction{
				{TotalRows: 10000, TotalSize: 10 * 1024 * 1024},
			},
			rowThreshold:  10000,
			sizeThreshold: 10 * 1024 * 1024,
			wantCount:     0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAnalyzer(Config{})
			got := a.DetectLargeTransactions(tt.transactions, tt.rowThreshold, tt.sizeThreshold)

			if len(got) != tt.wantCount {
				t.Errorf("DetectLargeTransactions() count = %d, want %d", len(got), tt.wantCount)
			}

			// Verify reason is set correctly
			for _, tx := range got {
				if tx.Reason != "rows" && tx.Reason != "size" && tx.Reason != "both" {
					t.Errorf("Invalid reason: %s", tx.Reason)
				}
			}

			// Verify results are sorted by size (descending)
			for i := 1; i < len(got); i++ {
				if got[i-1].Size < got[i].Size {
					t.Errorf("Results not sorted by size descending")
				}
			}
		})
	}
}
