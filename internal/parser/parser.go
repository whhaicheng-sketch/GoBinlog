// Package parser provides binlog file parsing functionality.
package parser

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/go-mysql-org/go-mysql/replication"
)

// EventType represents the type of a binlog event.
type EventType int

const (
	FormatDescriptionEvent EventType = iota
	QueryEvent
	TableMapEvent
	WriteRowsEvent
	UpdateRowsEvent
	DeleteRowsEvent
	XIDEvent   // Transaction commit
	BeginEvent // Transaction start (QUERY "BEGIN")
	UnknownEvent
)

// Event represents a single binlog event.
type Event struct {
	Position     uint64    // Binlog file position offset
	Timestamp    time.Time // Event timestamp
	Type         EventType // Event type
	Database     string    // Database name
	Table        string    // Table name
	RowsAffected uint64    // Number of rows affected
	Size         uint64    // Event size in bytes
	Data         []byte    // Raw event data
}

// Transaction represents a complete database transaction.
// Constraint: Only contains transactions that start and end within a single binlog file.
type Transaction struct {
	BeginPosition uint64    // Transaction start position
	EndPosition   uint64    // Transaction end position
	BeginTime     time.Time // Transaction start time
	EndTime       time.Time // Transaction commit time
	Events        []Event   // List of events within the transaction
	TotalRows     uint64    // Total rows affected by transaction
	TotalSize     uint64    // Total binlog size occupied by transaction
}

// Duration returns the duration of the transaction.
func (t *Transaction) Duration() time.Duration {
	return t.EndTime.Sub(t.BeginTime)
}

// Parser defines the binlog parser interface.
type Parser interface {
	// Parse parses a binlog file and returns all events.
	Parse(ctx context.Context, r io.ReadSeeker) ([]Event, error)

	// ParseFile parses a binlog file by path and returns all events.
	// This method handles fault-tolerant parsing if enabled.
	ParseFile(ctx context.Context, filePath string) ([]Event, error)

	// ParseTransactions parses a binlog file and returns all complete transactions.
	// Constraint: Only returns transactions that start and end within the same file.
	ParseTransactions(ctx context.Context, r io.ReadSeeker) ([]Transaction, error)

	// ParseFileTransactions parses a binlog file by path and returns all complete transactions.
	// This method handles fault-tolerant parsing if enabled.
	ParseFileTransactions(ctx context.Context, filePath string) ([]Transaction, error)

	// GetServerVersion returns the MySQL server version from the binlog.
	GetServerVersion() string
}

// ParserOption configures a Parser.
type ParserOption func(*binlogParser)

// WithFaultTolerant enables fault-tolerant parsing mode.
// In this mode, the parser can handle active/incomplete binlog files
// by correcting the file size information in the binlog header.
func WithFaultTolerant() ParserOption {
	return func(p *binlogParser) {
		p.faultTolerant = true
	}
}

// NewParser creates a new binlog parser.
func NewParser(opts ...ParserOption) Parser {
	p := &binlogParser{}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// binlogParser implements the Parser interface using go-mysql library.
type binlogParser struct {
	faultTolerant bool   // Enable fault-tolerant parsing for active/incomplete files
	serverVersion string // MySQL server version from FORMAT_DESCRIPTION_EVENT
}

// Parse implements Parser.Parse.
func (p *binlogParser) Parse(ctx context.Context, r io.ReadSeeker) ([]Event, error) {
	// Seek to start
	_, err := r.Seek(0, io.SeekStart)
	if err != nil {
		return nil, fmt.Errorf("failed to seek to start: %w", err)
	}

	// Create a binlog parser
	binlogParser := replication.NewBinlogParser()
	binlogParser.SetRawMode(true)

	var events []Event

	// Define the callback function for processing events
	onEvent := func(event *replication.BinlogEvent) error {
		// Check context cancellation
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if event == nil {
			return nil
		}

		// Convert binlog event to our Event type
		ev := p.convertEvent(event)
		events = append(events, ev)

		return nil
	}

	// Parse events from the reader
	err = binlogParser.ParseReader(r, onEvent)
	if err != nil && err != io.EOF {
		// In fault-tolerant mode, if we got some events, return them with a warning
		if p.faultTolerant && len(events) > 0 {
			fmt.Fprintf(os.Stderr, "Warning: Partial parse - got %d events before error: %v\n", len(events), err)
			return events, nil
		}
		// Non-EOF error - log but return what we have
		return events, fmt.Errorf("parse error (partial results): %w", err)
	}

	return events, nil
}

// ParseFile parses a binlog file and returns all events.
// This is a convenience method that opens the file and handles fault-tolerant parsing.
func (p *binlogParser) ParseFile(ctx context.Context, filePath string) ([]Event, error) {
	// In fault-tolerant mode, always try to fix the file first
	if p.faultTolerant {
		// Get file info for size
		info, err := os.Stat(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to stat file: %w", err)
		}
		actualSize := info.Size()
		fmt.Fprintf(os.Stderr, "Fault-tolerant mode enabled, processing file: %s (size: %d)\n", filePath, actualSize)

		// Create a temporary copy with corrected header
		tmpFile, err := p.createFixedHeaderCopy(filePath, actualSize)
		if err != nil {
			return nil, fmt.Errorf("failed to create fixed header copy: %w", err)
		}
		defer os.Remove(tmpFile)

		// Verify the fixed file size
		fixedInfo, err := os.Stat(tmpFile)
		if err != nil {
			return nil, fmt.Errorf("failed to stat fixed file: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Fixed file size: %d\n", fixedInfo.Size())

		// Parse the fixed copy
		f, err := os.Open(tmpFile)
		if err != nil {
			return nil, fmt.Errorf("failed to open fixed copy: %w", err)
		}
		defer f.Close()

		// Seek to beginning before parsing
		_, err = f.Seek(0, io.SeekStart)
		if err != nil {
			return nil, fmt.Errorf("failed to seek to start: %w", err)
		}

		return p.Parse(ctx, f)
	}

	// Normal parsing - open the file directly
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	return p.Parse(ctx, f)
}

// ParseFileTransactions parses a binlog file by path and returns all complete transactions.
// This method handles fault-tolerant parsing if enabled.
func (p *binlogParser) ParseFileTransactions(ctx context.Context, filePath string) ([]Transaction, error) {
	// First, parse all events
	events, err := p.ParseFile(ctx, filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to parse events: %w", err)
	}

	// Aggregate events into transactions
	transactions := p.aggregateTransactions(events)

	return transactions, nil
}

// GetServerVersion returns the MySQL server version from the binlog.
func (p *binlogParser) GetServerVersion() string {
	return p.serverVersion
}

// needsHeaderFix checks if the binlog file header needs to be fixed.
// Active binlog files may have incorrect size information in the header.
func (p *binlogParser) needsHeaderFix(f *os.File, actualSize int64) (bool, error) {
	// Seek to start to check the header
	_, err := f.Seek(0, io.SeekStart)
	if err != nil {
		return false, err
	}

	// Read magic number (4 bytes)
	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil {
		return false, err
	}

	// Check if this is a valid binlog file
	if !bytes.Equal(magic, []byte{0xfe, 0x62, 0x69, 0x6e}) {
		return false, fmt.Errorf("invalid binlog magic number")
	}

	// Read the Format Description Event to check the file size
	// The Format Description Event starts immediately after the magic number
	// Event header is 19 bytes: 4 (timestamp) + 1 (type) + 4 (server_id) + 4 (event_size) + 4 (log_pos) + 2 (flags)
	eventHeader := make([]byte, 19)
	if _, err := io.ReadFull(f, eventHeader); err != nil {
		return false, err
	}

	// Check event type (byte 4) - should be FORMAT_DESCRIPTION_EVENT (0x0F)
	eventType := eventHeader[4]
	if eventType != 0x0F {
		// Not a Format Description Event, might be a corrupted file
		return false, nil
	}

	// Read event size (bytes 9-12, little-endian)
	eventSize := binary.LittleEndian.Uint32(eventHeader[9:13])

	// The event size includes the 19-byte header
	if eventSize < 19 {
		return false, nil
	}

	// In normal binlog files, the Format Description Event size is typically around 50-100 bytes
	// If it's unreasonably large, the file header might be corrupted
	// However, we can't reliably detect this without parsing

	// For active binlog files, the real issue is that go-mysql tries to read
	// events based on positions stored in event headers, which may point beyond
	// the actual file size.

	// Try to read to the end to see if we get EOF unexpectedly
	_, err = f.Seek(0, io.SeekStart)
	if err != nil {
		return false, err
	}

	// Try parsing with a small limit to detect if it's an active file
	binlogParser := replication.NewBinlogParser()
	binlogParser.SetRawMode(true)

	eventsRead := 0
	parseErr := binlogParser.ParseReader(f, func(event *replication.BinlogEvent) error {
		eventsRead++
		// Only read first few events to check
		if eventsRead >= 5 {
			return io.EOF
		}
		return nil
	})

	// If we get an error about size mismatch and read some events, it's likely an active file
	if parseErr != nil && eventsRead > 0 {
		errStr := parseErr.Error()
		// Check for common error patterns from go-mysql when reading active files
		if contains(errStr, "EOF") || contains(errStr, "need") || contains(errStr, "get event") {
			return true, nil
		}
	}

	return false, nil
}

// createFixedHeaderCopy creates a temporary copy of the binlog file with corrected header.
func (p *binlogParser) createFixedHeaderCopy(srcPath string, actualSize int64) (string, error) {
	// Create a temporary file
	tmpFile, err := os.CreateTemp("", "gobinlog-fixed-*.binlog")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	defer tmpFile.Close()

	// Open the source file for copying
	src, err := os.Open(srcPath)
	if err != nil {
		os.Remove(tmpPath)
		return "", err
	}
	defer src.Close()

	// Copy the entire file
	_, err = io.Copy(tmpFile, src)
	if err != nil {
		os.Remove(tmpPath)
		return "", err
	}

	// Close the temp file so we can reopen it for truncation
	tmpFile.Close()

	// Try to find the last valid event position and truncate there
	err = p.truncateToValidEvent(tmpPath, actualSize)
	if err != nil {
		os.Remove(tmpPath)
		return "", fmt.Errorf("truncateToValidEvent failed: %w", err)
	}

	return tmpPath, nil
}

// truncateToValidEvent truncates the file to the last valid event position
// AND fixes the log_pos fields in event headers to point within the file.
// This is necessary because active binlog files have log_pos values that point
// to pre-allocated positions beyond the actual file size.
func (p *binlogParser) truncateToValidEvent(filePath string, originalSize int64) error {
	// Open the source file for reading
	src, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer src.Close()

	// Get the actual file size
	fileSize, err := src.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}

	// Read and verify magic number
	_, err = src.Seek(0, io.SeekStart)
	if err != nil {
		return err
	}
	magic := make([]byte, 4)
	if _, err := io.ReadFull(src, magic); err != nil {
		return err
	}
	if !bytes.Equal(magic, []byte{0xfe, 0x62, 0x69, 0x6e}) {
		return fmt.Errorf("invalid binlog magic number")
	}

	// Create a new temp file for the fixed output
	tmpPath := filePath + ".fixed"
	tmp, err := os.Create(tmpPath)
	if err != nil {
		return err
	}

	// Write magic number to temp file
	if _, err := tmp.Write(magic); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}

	// Scan events and write them to the temp file with fixed log_pos values
	currentPos := int64(4)
	eventCount := 0
	var maxLogPos uint32 = 0

	for currentPos < fileSize {
		// Seek to current position
		_, err = src.Seek(currentPos, io.SeekStart)
		if err != nil {
			break
		}

		// Read event header (19 bytes)
		header := make([]byte, 19)
		_, err = io.ReadFull(src, header)
		if err != nil {
			// Can't read complete header, stop here
			break
		}

		// Parse event size (bytes 9-12, little-endian)
		eventSize := int64(binary.LittleEndian.Uint32(header[9:13]))
		if eventSize < 19 || eventSize > (1<<30) {
			// Invalid event size, stop here
			break
		}

		// Check if event extends beyond file
		if currentPos+eventSize > fileSize {
			// Event is incomplete, stop here
			break
		}

		// Read current log_pos (bytes 13-16, little-endian)
		currentLogPos := binary.LittleEndian.Uint32(header[13:17])
		if currentLogPos > maxLogPos {
			maxLogPos = currentLogPos
		}

		// Calculate the next event position
		nextPos := currentPos + eventSize

		// Fix log_pos to point to the actual next event position
		binary.LittleEndian.PutUint32(header[13:17], uint32(nextPos))

		// Write the fixed header to temp file
		if _, err := tmp.Write(header); err != nil {
			tmp.Close()
			os.Remove(tmpPath)
			return err
		}

		// Copy the rest of the event (excluding the 19-byte header)
		eventBodySize := eventSize - 19
		eventBody := make([]byte, eventBodySize)
		if _, err := io.ReadFull(src, eventBody); err != nil {
			break
		}
		if _, err := tmp.Write(eventBody); err != nil {
			tmp.Close()
			os.Remove(tmpPath)
			return err
		}

		eventCount++
		currentPos = nextPos
	}

	fmt.Printf("Processed %d events, max original log_pos: %d, final position: %d\n", eventCount, maxLogPos, currentPos)

	// Sync the temp file to ensure all data is written
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}

	// Close both files
	tmp.Close()
	src.Close()

	// Replace the original file with the fixed version
	if err := os.Remove(filePath); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, filePath); err != nil {
		os.Remove(tmpPath)
		return err
	}

	// Note: tmpPath no longer exists after successful rename, so we don't need to remove it

	return nil
}

// positionTracker wraps a ReadSeeker to track the current read position.
type positionTracker struct {
	io.ReadSeeker
	pos int64
}

func (p *positionTracker) Read(buf []byte) (int, error) {
	n, err := p.ReadSeeker.Read(buf)
	p.pos += int64(n)
	return n, err
}

func (p *positionTracker) Seek(offset int64, whence int) (int64, error) {
	newPos, err := p.ReadSeeker.Seek(offset, whence)
	p.pos = newPos
	return newPos, err
}

// contains checks if a string contains a substring (case-insensitive helper).
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// ParseTransactions implements Parser.ParseTransactions.
func (p *binlogParser) ParseTransactions(ctx context.Context, r io.ReadSeeker) ([]Transaction, error) {
	// First, parse all events
	events, err := p.Parse(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("failed to parse events: %w", err)
	}

	// Aggregate events into transactions
	transactions := p.aggregateTransactions(events)

	return transactions, nil
}

// convertEvent converts a go-mysql binlog event to our Event type.
func (p *binlogParser) convertEvent(event *replication.BinlogEvent) Event {
	ev := Event{
		Position:  uint64(event.Header.LogPos),
		Timestamp: time.Unix(int64(event.Header.Timestamp), 0),
		Size:      uint64(event.Header.EventSize),
	}

	switch event.Header.EventType {
	case replication.FORMAT_DESCRIPTION_EVENT:
		ev.Type = FormatDescriptionEvent
		// Extract server version
		if fde, ok := event.Event.(*replication.FormatDescriptionEvent); ok {
			// ServerVersion is 50 bytes, find null terminator
			version := string(fde.ServerVersion)
			if end := strings.IndexByte(version, 0); end > 0 {
				version = version[:end]
			}
			p.serverVersion = version
		}

	case replication.QUERY_EVENT:
		ev.Type = QueryEvent
		if queryEvent, ok := event.Event.(*replication.QueryEvent); ok {
			ev.Database = string(queryEvent.Schema)
			// Check if this is a BEGIN statement
			if queryEvent.Query != nil {
				queryStr := string(queryEvent.Query)
				if queryStr == "BEGIN" {
					ev.Type = BeginEvent
				}
			}
		}

	case replication.TABLE_MAP_EVENT:
		ev.Type = TableMapEvent
		if tableMapEvent, ok := event.Event.(*replication.TableMapEvent); ok {
			ev.Database = string(tableMapEvent.Schema)
			ev.Table = string(tableMapEvent.Table)
		}

	case replication.WRITE_ROWS_EVENTv1, replication.WRITE_ROWS_EVENTv2:
		ev.Type = WriteRowsEvent
		ev = p.fillRowsEvent(ev, event)

	case replication.UPDATE_ROWS_EVENTv1, replication.UPDATE_ROWS_EVENTv2:
		ev.Type = UpdateRowsEvent
		ev = p.fillRowsEvent(ev, event)

	case replication.DELETE_ROWS_EVENTv1, replication.DELETE_ROWS_EVENTv2:
		ev.Type = DeleteRowsEvent
		ev = p.fillRowsEvent(ev, event)

	case replication.XID_EVENT:
		ev.Type = XIDEvent

	default:
		ev.Type = UnknownEvent
	}

	return ev
}

// fillRowsEvent fills database/table info for row events.
func (p *binlogParser) fillRowsEvent(ev Event, binlogEvent *replication.BinlogEvent) Event {
	// Row events reference the previous TableMapEvent
	// For now, we'll leave Database and Table empty
	// A more complete implementation would track the last TableMapEvent
	return ev
}

// aggregateTransactions aggregates events into complete transactions.
func (p *binlogParser) aggregateTransactions(events []Event) []Transaction {
	var transactions []Transaction
	var currentTx *Transaction

	for _, event := range events {
		switch event.Type {
		case BeginEvent:
			// Start a new transaction
			if currentTx != nil {
				// Previous transaction wasn't properly closed - discard it
				currentTx = nil
			}
			currentTx = &Transaction{
				BeginPosition: event.Position,
				BeginTime:     event.Timestamp,
				Events:        []Event{event},
			}

		case XIDEvent:
			// Commit the current transaction
			if currentTx != nil {
				currentTx.EndPosition = event.Position
				currentTx.EndTime = event.Timestamp
				currentTx.Events = append(currentTx.Events, event)

				// Calculate totals
				for _, ev := range currentTx.Events {
					currentTx.TotalRows += ev.RowsAffected
					currentTx.TotalSize += ev.Size
				}

				transactions = append(transactions, *currentTx)
				currentTx = nil
			}

		default:
			// Add event to current transaction if one is active
			if currentTx != nil {
				currentTx.Events = append(currentTx.Events, event)
			}
		}
	}

	// Discard any incomplete transaction (started but not committed)
	return transactions
}

// ParseError represents a binlog parsing error with position information.
type ParseError struct {
	Position uint64 // Error position in binlog file
	Message  string // Error description
	Err      error  // Wrapped error
}

// Error returns the error message.
func (e *ParseError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("parse error at position %d: %s: %v", e.Position, e.Message, e.Err)
	}
	return fmt.Sprintf("parse error at position %d: %s", e.Position, e.Message)
}

// Unwrap returns the wrapped error for error unwrapping.
func (e *ParseError) Unwrap() error {
	return e.Err
}
