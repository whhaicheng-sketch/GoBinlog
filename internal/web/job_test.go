// Package web provides HTTP server functionality for the GoBinlog dashboard.
package web

import (
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
)

// TestNewJob tests the NewJob constructor.
func TestNewJob(t *testing.T) {
	tests := []struct {
		name string
		id   string
	}{
		{
			name: "valid job id",
			id:   "test-job-123",
		},
		{
			name: "empty job id",
			id:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := NewJob(tt.id)

			if job == nil {
				t.Fatal("NewJob() returned nil")
			}

			if job.ID != tt.id {
				t.Errorf("ID = %s, want %s", job.ID, tt.id)
			}

			if job.Status != JobStatusPending {
				t.Errorf("Status = %s, want %s", job.Status, JobStatusPending)
			}

			if job.CreatedAt.IsZero() {
				t.Error("CreatedAt should not be zero")
			}

			if job.StartedAt != nil {
				t.Error("StartedAt should be nil initially")
			}

			if job.FinishedAt != nil {
				t.Error("FinishedAt should be nil initially")
			}
		})
	}
}

// TestJobStatusTransitions tests job status transitions.
func TestJobStatusTransitions(t *testing.T) {
	tests := []struct {
		name      string
		from      JobStatus
		to        JobStatus
		wantError bool
	}{
		{
			name: "pending to running",
			from: JobStatusPending,
			to:   JobStatusRunning,
		},
		{
			name: "running to completed",
			from: JobStatusRunning,
			to:   JobStatusCompleted,
		},
		{
			name: "running to failed",
			from: JobStatusRunning,
			to:   JobStatusFailed,
		},
		{
			name: "pending to completed",
			from: JobStatusPending,
			to:   JobStatusCompleted,
		},
		{
			name: "pending to failed",
			from: JobStatusPending,
			to:   JobStatusFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := NewJob("test-job")
			job.SetStatus(tt.from)

			// Allow a small delay for timestamp differences
			time.Sleep(1 * time.Millisecond)

			job.SetStatus(tt.to)

			if job.GetStatus() != tt.to {
				t.Errorf("GetStatus() = %s, want %s", job.GetStatus(), tt.to)
			}

			// Check timestamp transitions
			if tt.to == JobStatusRunning && job.StartedAt == nil {
				t.Error("StartedAt should be set when status is running")
			}

			if tt.to == JobStatusCompleted && job.FinishedAt == nil {
				t.Error("FinishedAt should be set when status is completed")
			}

			if tt.to == JobStatusFailed && job.FinishedAt == nil {
				t.Error("FinishedAt should be set when status is failed")
			}

			// Verify time ordering
			if job.StartedAt != nil && job.FinishedAt != nil {
				if job.FinishedAt.Before(*job.StartedAt) {
					t.Error("FinishedAt should be after StartedAt")
				}
			}
		})
	}
}

// TestJobSetResult tests setting job results.
func TestJobSetResult(t *testing.T) {
	job := NewJob("test-job")

	result := &analyzer.AnalysisResult{
		File: analyzer.FileInfo{
			Path: "/test/path.binlog",
		},
	}

	job.SetResult(result)

	if job.Result == nil {
		t.Error("Result should not be nil after SetResult")
	}

	if job.Result.File.Path != "/test/path.binlog" {
		t.Errorf("Result.File.Path = %s, want /test/path.binlog", job.Result.File.Path)
	}
}

// TestJobSetError tests setting job errors.
func TestJobSetError(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantMsg string
	}{
		{
			name:    "valid error",
			err:     &testError{msg: "test error"},
			wantMsg: "test error",
		},
		{
			name:    "nil error",
			err:     nil,
			wantMsg: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := NewJob("test-job")
			job.SetError(tt.err)

			if job.Error != tt.wantMsg {
				t.Errorf("Error = %s, want %s", job.Error, tt.wantMsg)
			}
		})
	}
}

// TestJobStatusValues tests all status values are valid.
func TestJobStatusValues(t *testing.T) {
	tests := []struct {
		status JobStatus
		want   string
	}{
		{JobStatusPending, "pending"},
		{JobStatusRunning, "running"},
		{JobStatusCompleted, "completed"},
		{JobStatusFailed, "failed"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if string(tt.status) != tt.want {
				t.Errorf("JobStatus = %s, want %s", tt.status, tt.want)
			}
		})
	}
}

// testError is a simple error implementation for testing.
type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}
