// Package analyzer provides binlog analysis functionality.
package analyzer

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

// AnalysisResult is the complete analysis result.
type AnalysisResult struct {
	File         FileInfo            // File information
	Transactions TransactionAnalysis // Transaction analysis results
	Tables       []TableStatistic    // Per-table statistics
	Speed        SpeedAnalysis       // Speed analysis
	Summary      Summary             // Summary warnings
}

// FileInfo contains basic file information.
type FileInfo struct {
	Path       string    // File path
	Size       uint64    // File size in bytes
	StartTime  time.Time // First event time
	EndTime    time.Time // Last event time
	EventCount uint64    // Total event count
}

// TransactionAnalysis contains transaction analysis results.
type TransactionAnalysis struct {
	LongTransactions  []LongTransaction  // List of long transactions
	LargeTransactions []LargeTransaction // List of large transactions
}

// LongTransaction contains information about a long transaction.
type LongTransaction struct {
	BeginPosition uint64        // Start position
	Duration      time.Duration // Duration
	Rows          uint64        // Affected rows
	Size          uint64        // Size in bytes
}

// LargeTransaction contains information about a large transaction.
type LargeTransaction struct {
	BeginPosition uint64  // Start position
	Rows          uint64  // Affected rows
	Size          uint64  // Size in bytes
	Reason        string  // Reason: "rows", "size", or "both"
}

// TableStatistic contains per-table statistics.
type TableStatistic struct {
	Table      string // "database.table"
	TotalSize  uint64 // Total binlog size
	EventCount uint64 // Total events
	TotalRows  uint64 // Total rows
}

// SpeedAnalysis contains speed analysis results.
type SpeedAnalysis struct {
	Overall   OverallSpeed   // Overall speed
	Segments  []SpeedSegment // Time-segmented speed
	Peaks     []SpeedPeak    // Speed peaks
}

// OverallSpeed contains overall speed statistics.
type OverallSpeed struct {
	BytesPerSecond  float64       // Average bytes/second
	EventsPerSecond float64       // Average events/second
	Duration        time.Duration // Total duration
}

// SpeedSegment contains speed data for a time segment.
type SpeedSegment struct {
	StartTime       time.Time // Segment start time
	EndTime         time.Time // Segment end time
	BytesPerSecond  float64   // Bytes/second in this segment
	EventsPerSecond float64   // Events/second in this segment
}

// SpeedPeak contains information about a speed peak.
type SpeedPeak struct {
	Time            time.Time // Peak time
	BytesPerSecond  float64   // Bytes/second at peak
	EventsPerSecond float64   // Events/second at peak
	IsAnomaly       bool      // Whether this is an anomaly peak
}

// Summary contains summary information.
type Summary struct {
	HasWarnings  bool     // Whether there are warnings
	WarningCount int      // Total warning count
	Warnings     []string // Warning details
}

// Config is the analyzer configuration.
type Config struct {
	LongTransactionThreshold time.Duration
	LargeTransactionRows     uint64
	LargeTransactionSize     uint64
	SpeedWindowSize          time.Duration
	SpeedPeakThreshold       float64
}

// Analyzer defines the analyzer interface.
type Analyzer interface {
	// Analyze performs complete analysis.
	Analyze(ctx context.Context, events []parser.Event, transactions []parser.Transaction) (*AnalysisResult, error)

	// DetectLongTransactions detects long transactions.
	DetectLongTransactions(transactions []parser.Transaction, threshold time.Duration) []LongTransaction

	// DetectLargeTransactions detects large transactions.
	DetectLargeTransactions(transactions []parser.Transaction, rowThreshold, sizeThreshold uint64) []LargeTransaction

	// AnalyzePerTableStatistics analyzes per-table statistics.
	AnalyzePerTableStatistics(events []parser.Event) []TableStatistic

	// AnalyzeSpeed analyzes generation speed.
	AnalyzeSpeed(events []parser.Event, windowSize time.Duration, peakThreshold float64) (*SpeedAnalysis, error)
}

// NewAnalyzer creates a new analyzer.
func NewAnalyzer(cfg Config) Analyzer {
	return &analyzerImpl{cfg: cfg}
}

// analyzerImpl implements the Analyzer interface.
type analyzerImpl struct {
	cfg Config
}

// Analyze performs complete analysis.
func (a *analyzerImpl) Analyze(ctx context.Context, events []parser.Event, transactions []parser.Transaction) (*AnalysisResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	// Check context cancellation
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	result := &AnalysisResult{
		File: FileInfo{
			EventCount: uint64(len(events)),
		},
		Transactions: TransactionAnalysis{},
		Tables:       a.AnalyzePerTableStatistics(events),
		Summary:      Summary{},
	}

	// Set file time range
	if len(events) > 0 {
		result.File.StartTime = events[0].Timestamp
		result.File.EndTime = events[len(events)-1].Timestamp
	}

	// Calculate file size
	for _, ev := range events {
		result.File.Size += ev.Size
	}

	// Analyze transactions
	result.Transactions.LongTransactions = a.DetectLongTransactions(transactions, a.cfg.LongTransactionThreshold)
	result.Transactions.LargeTransactions = a.DetectLargeTransactions(transactions, a.cfg.LargeTransactionRows, a.cfg.LargeTransactionSize)

	// Analyze speed
	speed, err := a.AnalyzeSpeed(events, a.cfg.SpeedWindowSize, a.cfg.SpeedPeakThreshold)
	if err != nil {
		return nil, fmt.Errorf("speed analysis failed: %w", err)
	}
	result.Speed = *speed

	// Build summary
	result.Summary.HasWarnings = len(result.Transactions.LongTransactions) > 0 || len(result.Transactions.LargeTransactions) > 0
	result.Summary.WarningCount = len(result.Transactions.LongTransactions) + len(result.Transactions.LargeTransactions)

	return result, nil
}

// DetectLongTransactions detects long transactions.
func (a *analyzerImpl) DetectLongTransactions(transactions []parser.Transaction, threshold time.Duration) []LongTransaction {
	var longTxs []LongTransaction

	for _, tx := range transactions {
		duration := tx.Duration()
		if duration > threshold {
			longTx := LongTransaction{
				BeginPosition: tx.BeginPosition,
				Duration:      duration,
				Rows:          tx.TotalRows,
				Size:          tx.TotalSize,
			}
			longTxs = append(longTxs, longTx)
		}
	}

	// Sort by duration descending
	sort.Slice(longTxs, func(i, j int) bool {
		return longTxs[i].Duration > longTxs[j].Duration
	})

	return longTxs
}

// DetectLargeTransactions detects large transactions.
func (a *analyzerImpl) DetectLargeTransactions(transactions []parser.Transaction, rowThreshold, sizeThreshold uint64) []LargeTransaction {
	var largeTxs []LargeTransaction

	for _, tx := range transactions {
		exceedsRows := tx.TotalRows > rowThreshold
		exceedsSize := tx.TotalSize > sizeThreshold

		if exceedsRows || exceedsSize {
			var reason string
			if exceedsRows && exceedsSize {
				reason = "both"
			} else if exceedsRows {
				reason = "rows"
			} else {
				reason = "size"
			}

			largeTx := LargeTransaction{
				BeginPosition: tx.BeginPosition,
				Rows:          tx.TotalRows,
				Size:          tx.TotalSize,
				Reason:        reason,
			}
			largeTxs = append(largeTxs, largeTx)
		}
	}

	// Sort by size descending
	sort.Slice(largeTxs, func(i, j int) bool {
		return largeTxs[i].Size > largeTxs[j].Size
	})

	return largeTxs
}

// AnalyzePerTableStatistics analyzes per-table statistics.
func (a *analyzerImpl) AnalyzePerTableStatistics(events []parser.Event) []TableStatistic {
	// Map to aggregate stats by table
	tableStats := make(map[string]*TableStatistic)

	for _, ev := range events {
		// Skip events without table information
		if ev.Database == "" || ev.Table == "" {
			continue
		}

		fullName := fmt.Sprintf("%s.%s", ev.Database, ev.Table)

		if _, exists := tableStats[fullName]; !exists {
			tableStats[fullName] = &TableStatistic{
				Table: fullName,
			}
		}

		stat := tableStats[fullName]
		stat.TotalSize += ev.Size
		stat.EventCount++
		stat.TotalRows += ev.RowsAffected
	}

	// Convert map to slice
	var result []TableStatistic
	for _, stat := range tableStats {
		result = append(result, *stat)
	}

	// Sort by TotalSize descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].TotalSize > result[j].TotalSize
	})

	return result
}

// AnalyzeSpeed analyzes generation speed.
func (a *analyzerImpl) AnalyzeSpeed(events []parser.Event, windowSize time.Duration, peakThreshold float64) (*SpeedAnalysis, error) {
	if len(events) == 0 {
		return &SpeedAnalysis{}, nil
	}

	startTime := events[0].Timestamp
	endTime := events[len(events)-1].Timestamp
	duration := endTime.Sub(startTime)

	// Calculate overall speed
	var totalSize uint64
	for _, ev := range events {
		totalSize += ev.Size
	}

	overallSpeed := OverallSpeed{
		Duration:        duration,
		BytesPerSecond:  float64(totalSize) / duration.Seconds(),
		EventsPerSecond: float64(len(events)) / duration.Seconds(),
	}

	// Segment events by time window
	segments := a.segmentByTimeWindow(events, windowSize)

	// Find peaks
	peaks := a.findPeaks(segments, peakThreshold)

	return &SpeedAnalysis{
		Overall:  overallSpeed,
		Segments: segments,
		Peaks:    peaks,
	}, nil
}

// segmentByTimeWindow segments events by time window.
func (a *analyzerImpl) segmentByTimeWindow(events []parser.Event, windowSize time.Duration) []SpeedSegment {
	if len(events) < 2 || windowSize == 0 {
		return nil
	}

	startTime := events[0].Timestamp
	var segments []SpeedSegment

	// Create segments based on time windows
	for {
		endTime := startTime.Add(windowSize)

		// Find events in this window
		var segmentEvents []parser.Event
		remainingEvents := false

		for _, ev := range events {
			if ev.Timestamp.Before(startTime) {
				continue
			}
			if ev.Timestamp.After(endTime) {
				remainingEvents = true
				break
			}
			segmentEvents = append(segmentEvents, ev)
		}

		if len(segmentEvents) == 0 {
			break
		}

		// Calculate segment speed
		var segmentSize uint64
		for _, ev := range segmentEvents {
			segmentSize += ev.Size
		}

		segment := SpeedSegment{
			StartTime:       startTime,
			EndTime:         endTime,
			BytesPerSecond:  float64(segmentSize) / windowSize.Seconds(),
			EventsPerSecond: float64(len(segmentEvents)) / windowSize.Seconds(),
		}
		segments = append(segments, segment)

		// Move to next window
		startTime = endTime

		// If we've processed all events, break
		if !remainingEvents {
			break
		}
	}

	return segments
}

// findPeaks finds speed peaks from segments.
func (a *analyzerImpl) findPeaks(segments []SpeedSegment, threshold float64) []SpeedPeak {
	if len(segments) == 0 {
		return nil
	}

	// Calculate average speed
	var totalBPS float64
	for _, seg := range segments {
		totalBPS += seg.BytesPerSecond
	}
	avgBPS := totalBPS / float64(len(segments))

	var peaks []SpeedPeak
	for _, seg := range segments {
		isAnomaly := seg.BytesPerSecond > avgBPS*threshold

		peak := SpeedPeak{
			Time:            seg.StartTime,
			BytesPerSecond:  seg.BytesPerSecond,
			EventsPerSecond: seg.EventsPerSecond,
			IsAnomaly:       isAnomaly,
		}

		// Only include as peak if it's above average
		if seg.BytesPerSecond > avgBPS {
			peaks = append(peaks, peak)
		}
	}

	return peaks
}
