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
	buf.WriteString(fmt.Sprintf("Time Range: %s - %s (%s)\n\n",
		formatTime(result.File.StartTime),
		formatTime(result.File.EndTime),
		formatDuration(result.File.EndTime.Sub(result.File.StartTime))))

	// Long Transactions
	buf.WriteString("1. Long Transactions")
	if len(result.Transactions.LongTransactions) > 0 {
		buf.WriteString(fmt.Sprintf(" (Threshold: %s)\n", formatDuration(result.Transactions.LongTransactions[0].Duration)))
		buf.WriteString(fmt.Sprintf("   WARNING: Found %d long transaction(s)\n", len(result.Transactions.LongTransactions)))
		buf.WriteString("   ┌──────────────┬─────────────┬─────────┬──────────┐\n")
		buf.WriteString("   │ Start Pos    │ Duration    │ Rows    │ Size     │\n")
		buf.WriteString("   ├──────────────┼─────────────┼─────────┼──────────┤\n")
		for _, tx := range result.Transactions.LongTransactions {
			buf.WriteString(fmt.Sprintf("   │ %-12d │ %-11s │ %-7d │ %-8s │\n",
				tx.BeginPosition,
				formatDuration(tx.Duration),
				tx.Rows,
				formatBytes(tx.Size)))
		}
		buf.WriteString("   └──────────────┴─────────────┴─────────┴──────────┘\n\n")
	} else {
		buf.WriteString("   OK: No long transactions found\n\n")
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
		buf.WriteString("   ┌──────────────┬─────────┬──────────┬────────┐\n")
		buf.WriteString("   │ Start Pos    │ Rows    │ Size     │ Reason │\n")
		buf.WriteString("   ├──────────────┼─────────┼──────────┼────────┤\n")
		for _, tx := range result.Transactions.LargeTransactions {
			buf.WriteString(fmt.Sprintf("   │ %-12d │ %-7d │ %-8s │ %-6s │\n",
				tx.BeginPosition,
				tx.Rows,
				formatBytes(tx.Size),
				tx.Reason))
		}
		buf.WriteString("   └──────────────┴─────────┴──────────┴────────┘\n\n")
	} else {
		buf.WriteString("   OK: No large transactions found\n\n")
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
				formatNumber(tbl.TotalRows)))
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
	if len(result.Speed.Peaks) > 0 {
		peak := result.Speed.Peaks[0]
		buf.WriteString(fmt.Sprintf("   Peak: %s/s at %s\n",
			formatBytes(int64(peak.BytesPerSecond)),
			formatTime(peak.Time)))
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
	buf.WriteString(fmt.Sprintf("**Time Range**: %s - %s (%s)\n\n",
		formatTime(result.File.StartTime),
		formatTime(result.File.EndTime),
		formatDuration(result.File.EndTime.Sub(result.File.StartTime))))

	// Long Transactions
	buf.WriteString("## 1. Long Transactions\n\n")
	if len(result.Transactions.LongTransactions) > 0 {
		buf.WriteString(fmt.Sprintf("⚠️ **WARNING**: Found %d long transaction(s)\n\n",
			len(result.Transactions.LongTransactions)))
		buf.WriteString("| Start Pos | Duration | Rows | Size |\n")
		buf.WriteString("|-----------|----------|------|------|\n")
		for _, tx := range result.Transactions.LongTransactions {
			buf.WriteString(fmt.Sprintf("| %d | %s | %d | %s |\n",
				tx.BeginPosition,
				formatDuration(tx.Duration),
				tx.Rows,
				formatBytes(tx.Size)))
		}
	} else {
		buf.WriteString("✅ OK: No long transactions found\n")
	}
	buf.WriteString("\n")

	// Large Transactions
	buf.WriteString("## 2. Large Transactions\n\n")
	if len(result.Transactions.LargeTransactions) > 0 {
		buf.WriteString(fmt.Sprintf("⚠️ **WARNING**: Found **%d** large transaction(s)\n\n",
			len(result.Transactions.LargeTransactions)))
		buf.WriteString("| Start Pos | Rows | Size | Reason |\n")
		buf.WriteString("|-----------|------|------|--------|\n")
		for _, tx := range result.Transactions.LargeTransactions {
			buf.WriteString(fmt.Sprintf("| %d | %s | %s | **%s** |\n",
				tx.BeginPosition,
				formatNumber(tx.Rows),
				formatBytes(tx.Size),
				tx.Reason))
		}
	} else {
		buf.WriteString("✅ OK: No large transactions found\n")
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
				formatNumber(tbl.TotalRows)))
		}
	}
	buf.WriteString("\n")

	// Generation Speed
	buf.WriteString("## 4. Generation Speed\n\n")
	buf.WriteString(fmt.Sprintf("- **Overall**: %s/s, %.2f events/s\n",
		formatBytes(int64(result.Speed.Overall.BytesPerSecond)),
		result.Speed.Overall.EventsPerSecond))
	if len(result.Speed.Peaks) > 0 {
		peak := result.Speed.Peaks[0]
		buf.WriteString(fmt.Sprintf("- **Peak**: %s/s at %s",
			formatBytes(int64(peak.BytesPerSecond)),
			formatTime(peak.Time)))
		if peak.IsAnomaly {
			buf.WriteString(" ⚠️ *anomaly*")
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
		// For speed values, format as bytes without units
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%v", v)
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
