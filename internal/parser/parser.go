// Package parser provides binlog file parsing functionality.
package parser

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/go-mysql-org/go-mysql/replication"
)

// EventType represents the type of a binlog event.
type EventType int

const (
	QueryEvent    EventType = iota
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

	// ParseTransactions parses a binlog file and returns all complete transactions.
	// Constraint: Only returns transactions that start and end within the same file.
	ParseTransactions(ctx context.Context, r io.ReadSeeker) ([]Transaction, error)
}

// NewParser creates a new binlog parser.
func NewParser() Parser {
	return &binlogParser{}
}

// binlogParser implements the Parser interface using go-mysql library.
type binlogParser struct{}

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
		// Non-EOF error - log but return what we have
		return events, fmt.Errorf("parse error (partial results): %w", err)
	}

	return events, nil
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
