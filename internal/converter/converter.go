// Package converter provides report format conversion functionality.
package converter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
)

// Format represents the output format.
type Format string

const (
	FormatText     Format = "text"
	FormatJSON     Format = "json"
	FormatMarkdown Format = "markdown"
)

// Converter defines the report converter interface.
type Converter interface {
	// Convert converts an analysis result to report byte output.
	Convert(result *analyzer.AnalysisResult) ([]byte, error)
}

// NewConverter creates a converter for the specified format.
func NewConverter(format Format) (Converter, error) {
	switch format {
	case FormatText:
		return &TextConverter{ColorOutput: false}, nil
	case FormatJSON:
		return &JSONConverter{Indent: true}, nil
	case FormatMarkdown:
		return &MarkdownConverter{}, nil
	default:
		return nil, &ConversionError{Format: format, Err: ErrUnsupportedFormat}
	}
}

// TextConverter converts to text format.
type TextConverter struct {
	ColorOutput bool
}

// Convert converts the analysis result to text format.
func (c *TextConverter) Convert(result *analyzer.AnalysisResult) ([]byte, error) {
	if result == nil {
		return nil, fmt.Errorf("result cannot be nil")
	}

	var buf bytes.Buffer

	// Header
	buf.WriteString("GoBinlog Analysis Report")
	buf.WriteString("\n")
	buf.WriteString(strings.Repeat("=", 60))
	buf.WriteString("\n\n")

	// File Information
	buf.WriteString(fmt.Sprintf("File: %s\n", result.File.Path))
	buf.WriteString(fmt.Sprintf("Size: %s\n", formatBytes(result.File.Size)))
	if result.File.ServerVersion != "" {
		buf.WriteString(fmt.Sprintf("Version: %s\n", result.File.ServerVersion))
	}
	buf.WriteString(fmt.Sprintf("Time Range: %s - %s (%s)\n\n",
		formatTime(result.File.StartTime),
		formatTime(result.File.EndTime),
		formatDuration(result.File.EndTime.Sub(result.File.StartTime))))

	// Long Transactions
	buf.WriteString("1. Long Transactions")
	if len(result.Transactions.LongTransactions) > 0 {
		buf.WriteString(fmt.Sprintf(" (Threshold: %s)\n", formatDuration(result.Transactions.LongTransactionThreshold)))
		buf.WriteString(fmt.Sprintf("   WARNING: Found %d long transaction(s)\n", len(result.Transactions.LongTransactions)))
		buf.WriteString("   ┌──────────────┬──────────────┬─────────────┬─────────┬──────────┬────────────────┐\n")
		buf.WriteString("   │ Start Pos    │ Stop Pos     │ Duration    │ Rows    │ Size     │ Table           │\n")
		buf.WriteString("   ├──────────────┼──────────────┼─────────────┼─────────┼──────────┼────────────────┤\n")
		for _, tx := range result.Transactions.LongTransactions {
			tableInfo := ""
			if tx.TableName != "" {
				tableInfo = fmt.Sprintf("%s (%s)", tx.TableName, tx.OperationType)
			}
			buf.WriteString(fmt.Sprintf("   │ %-12d │ %-12d │ %-11s │ %-7d │ %-8s │ %-14s │\n",
				tx.BeginPosition,
				tx.EndPosition,
				formatDuration(tx.Duration),
				tx.Rows,
				formatBytes(tx.Size),
				tableInfo))
		}
		buf.WriteString("   └──────────────┴──────────────┴─────────────┴─────────┴──────────┴────────────────┘\n\n")
	} else {
		buf.WriteString(fmt.Sprintf("   OK: No long transactions found (threshold: %s)\n\n", formatDuration(result.Transactions.LongTransactionThreshold)))
	}

	// Large Transactions
	buf.WriteString("2. Large Transactions")
	if len(result.Transactions.LargeTransactions) > 0 {
		buf.WriteString("   WARNING: Found ")
		if len(result.Transactions.LargeTransactions) == 1 {
			buf.WriteString("1 large transaction\n")
		} else {
			buf.WriteString(fmt.Sprintf("%d large transactions\n", len(result.Transactions.LargeTransactions)))
		}
		buf.WriteString("   ┌──────────────┬──────────────┬─────────┬──────────┬────────┬────────────────┐\n")
		buf.WriteString("   │ Start Pos    │ Stop Pos     │ Rows    │ Size     │ Reason │ Table           │\n")
		buf.WriteString("   ├──────────────┼──────────────┼─────────┼──────────┼────────┼────────────────┤\n")
		for _, tx := range result.Transactions.LargeTransactions {
			tableInfo := ""
			if tx.TableName != "" {
				tableInfo = fmt.Sprintf("%s (%s)", tx.TableName, tx.OperationType)
			}
			buf.WriteString(fmt.Sprintf("   │ %-12d │ %-12d │ %-7d │ %-8s │ %-6s │ %-14s │\n",
				tx.BeginPosition,
				tx.EndPosition,
				tx.Rows,
				formatBytes(tx.Size),
				tx.Reason,
				tableInfo))
		}
		buf.WriteString("   └──────────────┴──────────────┴─────────┴──────────┴────────┴────────────────┘\n\n")
	} else {
		buf.WriteString(fmt.Sprintf("   OK: No large transactions found (threshold: >%s rows or >%s)\n\n",
			formatNumber(result.Transactions.LargeTxRowsThreshold),
			formatBytes(result.Transactions.LargeTxSizeThreshold)))
	}

	// Per-Table Statistics
	buf.WriteString("3. Per-Table Statistics")
	if len(result.Tables) > 0 {
		buf.WriteString("\n   ┌─────────────────────┬──────────┬─────────┬──────────┐\n")
		buf.WriteString("   │ Table               │ Size     │ Events  │ Rows     │\n")
		buf.WriteString("   ├─────────────────────┼──────────┼─────────┼──────────┤\n")
		for _, tbl := range result.Tables {
			buf.WriteString(fmt.Sprintf("   │ %-19s │ %-8s │ %-7d │ %-8s │\n",
				tbl.Table,
				formatBytes(tbl.TotalSize),
				tbl.EventCount,
				formatNumberWithCommas(tbl.TotalRows)))
		}
		buf.WriteString("   └─────────────────────┴──────────┴─────────┴──────────┘\n\n")
	} else {
		buf.WriteString("   No table data available\n\n")
	}

	// Generation Speed
	buf.WriteString("4. Generation Speed\n")
	buf.WriteString(fmt.Sprintf("   Overall: %s/s, %.2f events/s\n",
		formatBytes(int64(result.Speed.Overall.BytesPerSecond)),
		result.Speed.Overall.EventsPerSecond))

	// Min/Max statistics (if we have segments to calculate from)
	if result.Speed.Overall.MinBytesPerSec > 0 || result.Speed.Overall.MaxBytesPerSec > 0 {
		buf.WriteString(fmt.Sprintf("   Min: %s/s, %.2f events/s\n",
			formatBytes(result.Speed.Overall.MinBytesPerSec),
			result.Speed.Overall.MinEventsPerSec))
		buf.WriteString(fmt.Sprintf("   Max: %s/s, %.2f events/s\n",
			formatBytes(result.Speed.Overall.MaxBytesPerSec),
			result.Speed.Overall.MaxEventsPerSec))
	}

	if len(result.Speed.Peaks) > 0 {
		peak := result.Speed.Peaks[0]
		buf.WriteString(fmt.Sprintf("   Peak: %s/s at %s\n",
			formatBytes(peak.BytesPerSecond),
			formatTime(peak.Time)))
	}

	// Time segments table
	if len(result.Speed.Segments) > 0 {
		buf.WriteString("   Time Segments:\n")

		// Calculate dynamic column widths
		timeRangeWidth := 17 // minimum for "HH:MM:SS - HH:MM:SS"
		durationWidth := len("Duration")
		totalWidth := len("Total")
		bytesWidth := len("Bytes/s")
		eventsWidth := len("Events/s")

		// First pass: find max widths
		for _, seg := range result.Speed.Segments {
			timeRange := fmt.Sprintf("%s - %s",
				seg.StartTime.Format("15:04:05"),
				seg.EndTime.Format("15:04:05"))
			if len(timeRange) > timeRangeWidth {
				timeRangeWidth = len(timeRange)
			}
			durationStr := formatDuration(seg.Duration)
			if len(durationStr) > durationWidth {
				durationWidth = len(durationStr)
			}
			totalStr := formatBytes(seg.TotalBytes)
			if len(totalStr) > totalWidth {
				totalWidth = len(totalStr)
			}
			bytesStr := formatBytes(seg.BytesPerSecond)
			if len(bytesStr) > bytesWidth {
				bytesWidth = len(bytesStr)
			}
			eventsStr := fmt.Sprintf("%.1f", seg.EventsPerSecond)
			if len(eventsStr) > eventsWidth {
				eventsWidth = len(eventsStr)
			}
		}

		// Ensure minimum widths
		if durationWidth < 8 {
			durationWidth = 8
		}
		if totalWidth < 8 {
			totalWidth = 8
		}
		if bytesWidth < 8 {
			bytesWidth = 8
		}
		if eventsWidth < 9 {
			eventsWidth = 9
		}

		// Build table with dynamic widths
		border := fmt.Sprintf("┌─%s─┬─%s─┬─%s─┬─%s─┬─%s─┐\n",
			strings.Repeat("─", timeRangeWidth),
			strings.Repeat("─", durationWidth),
			strings.Repeat("─", totalWidth),
			strings.Repeat("─", bytesWidth),
			strings.Repeat("─", eventsWidth))
		header := fmt.Sprintf("│ %-*s │ %-*s │ %-*s │ %-*s │ %-*s │\n",
			timeRangeWidth, "Time Range",
			durationWidth, "Duration",
			totalWidth, "Total",
			bytesWidth, "Bytes/s",
			eventsWidth, "Events/s")
		separator := fmt.Sprintf("├─%s─┼─%s─┼─%s─┼─%s─┼─%s─┤\n",
			strings.Repeat("─", timeRangeWidth),
			strings.Repeat("─", durationWidth),
			strings.Repeat("─", totalWidth),
			strings.Repeat("─", bytesWidth),
			strings.Repeat("─", eventsWidth))
		footer := fmt.Sprintf("└─%s─┴─%s─┴─%s─┴─%s─┴─%s─┘\n",
			strings.Repeat("─", timeRangeWidth),
			strings.Repeat("─", durationWidth),
			strings.Repeat("─", totalWidth),
			strings.Repeat("─", bytesWidth),
			strings.Repeat("─", eventsWidth))

		buf.WriteString("   " + border)
		buf.WriteString("   " + header)
		buf.WriteString("   " + separator)

		for _, seg := range result.Speed.Segments {
			timeRange := fmt.Sprintf("%s - %s",
				seg.StartTime.Format("15:04:05"),
				seg.EndTime.Format("15:04:05"))
			peakMarker := ""
			if seg.IsPeak {
				peakMarker = "*"
			}
			row := fmt.Sprintf("│ %-*s │ %-*s │ %-*s │ %-*s │ %-*.1f │%s\n",
				timeRangeWidth, timeRange,
				durationWidth, formatDuration(seg.Duration),
				totalWidth, formatBytes(seg.TotalBytes),
				bytesWidth, formatBytes(seg.BytesPerSecond),
				eventsWidth, seg.EventsPerSecond,
				peakMarker)
			buf.WriteString("   " + row)
		}
		buf.WriteString("   " + footer)
	}
	buf.WriteString("\n")

	return buf.Bytes(), nil
}

// JSONConverter converts to JSON format.
type JSONConverter struct {
	Indent bool
}

// Convert converts the analysis result to JSON format.
func (c *JSONConverter) Convert(result *analyzer.AnalysisResult) ([]byte, error) {
	if result == nil {
		return nil, fmt.Errorf("result cannot be nil")
	}

	var data []byte
	var err error

	if c.Indent {
		data, err = json.MarshalIndent(result, "", "  ")
	} else {
		data, err = json.Marshal(result)
	}

	if err != nil {
		return nil, fmt.Errorf("JSON marshaling failed: %w", err)
	}

	return data, nil
}

// MarkdownConverter converts to Markdown format.
type MarkdownConverter struct{}

// Convert converts the analysis result to Markdown format.
func (c *MarkdownConverter) Convert(result *analyzer.AnalysisResult) ([]byte, error) {
	if result == nil {
		return nil, fmt.Errorf("result cannot be nil")
	}

	var buf bytes.Buffer

	// Header
	buf.WriteString("# GoBinlog Analysis Report\n\n")

	// File Information
	buf.WriteString(fmt.Sprintf("**File**: %s\n", result.File.Path))
	buf.WriteString(fmt.Sprintf("**Size**: %s\n", formatBytes(result.File.Size)))
	if result.File.ServerVersion != "" {
		buf.WriteString(fmt.Sprintf("**Version**: %s\n", result.File.ServerVersion))
	}
	buf.WriteString(fmt.Sprintf("**Time Range**: %s - %s (%s)\n\n",
		formatTime(result.File.StartTime),
		formatTime(result.File.EndTime),
		formatDuration(result.File.EndTime.Sub(result.File.StartTime))))

	// Long Transactions
	buf.WriteString("## 1. Long Transactions\n\n")
	if len(result.Transactions.LongTransactions) > 0 {
		buf.WriteString(fmt.Sprintf("⚠️ **WARNING**: Found %d long transaction(s)\n\n",
			len(result.Transactions.LongTransactions)))
		buf.WriteString("| Start Pos | Stop Pos | Duration | Rows | Size | Table |\n")
		buf.WriteString("|-----------|----------|----------|------|------|-------|\n")
		for _, tx := range result.Transactions.LongTransactions {
			tableInfo := ""
			if tx.TableName != "" {
				tableInfo = fmt.Sprintf("%s (%s)", tx.TableName, tx.OperationType)
			}
			buf.WriteString(fmt.Sprintf("| %d | %d | %s | %d | %s | %s |\n",
				tx.BeginPosition,
				tx.EndPosition,
				formatDuration(tx.Duration),
				tx.Rows,
				formatBytes(tx.Size),
				tableInfo))
		}
	} else {
		buf.WriteString(fmt.Sprintf("✅ OK: No long transactions found (threshold: %s)\n", formatDuration(result.Transactions.LongTransactionThreshold)))
	}
	buf.WriteString("\n")

	// Large Transactions
	buf.WriteString("## 2. Large Transactions\n\n")
	if len(result.Transactions.LargeTransactions) > 0 {
		buf.WriteString(fmt.Sprintf("⚠️ **WARNING**: Found **%d** large transaction(s)\n\n",
			len(result.Transactions.LargeTransactions)))
		buf.WriteString("| Start Pos | Stop Pos | Rows | Size | Reason | Table |\n")
		buf.WriteString("|-----------|----------|------|------|--------|-------|\n")
		for _, tx := range result.Transactions.LargeTransactions {
			tableInfo := ""
			if tx.TableName != "" {
				tableInfo = fmt.Sprintf("%s (%s)", tx.TableName, tx.OperationType)
			}
			buf.WriteString(fmt.Sprintf("| %d | %d | %d | %s | **%s** | %s |\n",
				tx.BeginPosition,
				tx.EndPosition,
				tx.Rows,
				formatBytes(tx.Size),
				tx.Reason,
				tableInfo))
		}
	} else {
		buf.WriteString(fmt.Sprintf("✅ OK: No large transactions found (threshold: >%s rows or >%s)\n",
			formatNumber(result.Transactions.LargeTxRowsThreshold),
			formatBytes(result.Transactions.LargeTxSizeThreshold)))
	}
	buf.WriteString("\n")

	// Per-Table Statistics
	buf.WriteString("## 3. Per-Table Statistics\n\n")
	if len(result.Tables) > 0 {
		buf.WriteString("| Table | Size | Events | Rows |\n")
		buf.WriteString("|-------|------|--------|------|\n")
		for _, tbl := range result.Tables {
			buf.WriteString(fmt.Sprintf("| %s | %s | %d | %s |\n",
				tbl.Table,
				formatBytes(tbl.TotalSize),
				tbl.EventCount,
				formatNumberWithCommas(tbl.TotalRows)))
		}
	}
	buf.WriteString("\n")

	// Generation Speed
	buf.WriteString("## 4. Generation Speed\n\n")
	buf.WriteString(fmt.Sprintf("- **Overall**: %s/s, %.2f events/s\n",
		formatBytes(result.Speed.Overall.BytesPerSecond),
		result.Speed.Overall.EventsPerSecond))

	// Min/Max statistics
	if result.Speed.Overall.MinBytesPerSec > 0 || result.Speed.Overall.MaxBytesPerSec > 0 {
		buf.WriteString(fmt.Sprintf("- **Min**: %s/s, %.2f events/s\n",
			formatBytes(result.Speed.Overall.MinBytesPerSec),
			result.Speed.Overall.MinEventsPerSec))
		buf.WriteString(fmt.Sprintf("- **Max**: %s/s, %.2f events/s\n",
			formatBytes(result.Speed.Overall.MaxBytesPerSec),
			result.Speed.Overall.MaxEventsPerSec))
	}

	if len(result.Speed.Peaks) > 0 {
		peak := result.Speed.Peaks[0]
		buf.WriteString(fmt.Sprintf("- **Peak**: %s/s at %s",
			formatBytes(peak.BytesPerSecond),
			formatTime(peak.Time)))
		if peak.IsAnomaly {
			buf.WriteString(" ⚠️ *anomaly*")
		}
		buf.WriteString("\n")
	}

	// Time segments table
	if len(result.Speed.Segments) > 0 {
		buf.WriteString("\n### Time Segments\n\n")
		buf.WriteString("| Time Range | Duration | Total | Bytes/s | Events/s |\n")
		buf.WriteString("|------------|----------|-------|---------|----------|\n")
		for _, seg := range result.Speed.Segments {
			timeRange := fmt.Sprintf("%s - %s",
				seg.StartTime.Format("15:04:05"),
				seg.EndTime.Format("15:04:05"))
			peakMarker := ""
			if seg.IsPeak {
				peakMarker = "*"
			}
			buf.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %.1f |%s\n",
				timeRange,
				formatDuration(seg.Duration),
				formatBytes(seg.TotalBytes),
				formatBytes(seg.BytesPerSecond),
				seg.EventsPerSecond,
				peakMarker))
		}
	}

	buf.WriteString("\n")

	return buf.Bytes(), nil
}

// ConversionError represents a conversion error.
type ConversionError struct {
	Format Format
	Err    error
}

func (e *ConversionError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("conversion to %s failed: %v", e.Format, e.Err)
	}
	return fmt.Sprintf("conversion to %s failed", e.Format)
}

func (e *ConversionError) Unwrap() error {
	return e.Err
}

// ErrUnsupportedFormat is returned when an unsupported format is requested.
var ErrUnsupportedFormat = fmt.Errorf("unsupported format")

// Helper functions for formatting

func formatBytes(b interface{}) string {
	var value uint64
	switch v := b.(type) {
	case int:
		value = uint64(v)
	case int64:
		value = uint64(v)
	case uint64:
		value = v
	case float64:
		// For speed values (float64), format with B unit
		if v < 1024 {
			return fmt.Sprintf("%.1f B", v)
		}
		// For larger values, use KB, MB, etc.
		const unit = 1024
		if v < unit {
			return fmt.Sprintf("%.1f B", v)
		}
		div, exp := float64(unit), 0
		for n := v / unit; n >= unit; n /= unit {
			div *= unit
			exp++
		}
		return fmt.Sprintf("%.1f %cB", v/div, "KMGTPE"[exp])
	default:
		return fmt.Sprintf("%v", b)
	}

	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	div, exp := uint64(unit), 0
	for n := value / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(value)/float64(div), "KMGTPE"[exp])
}

func formatNumber(n uint64) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	if n < 1000000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	if n < 1000000000 {
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	}
	return fmt.Sprintf("%.1fG", float64(n)/1000000000)
}

func formatTime(t interface{}) string {
	return fmt.Sprintf("%v", t)
}

func formatDuration(d interface{}) string {
	return fmt.Sprintf("%v", d)
}

// formatNumberWithCommas formats a number with thousand separators (e.g., 2,700,000)
func formatNumberWithCommas(n uint64) string {
	str := fmt.Sprintf("%d", n)
	var result []rune
	for i, ch := range str {
		if i > 0 && (len(str)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, ch)
	}
	return string(result)
}
