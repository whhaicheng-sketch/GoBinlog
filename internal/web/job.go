// Package web provides HTTP server functionality for the GoBinlog dashboard.
package web

import (
	"sync"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
)

// JobStatus represents the status of an analysis job.
type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusRunning   JobStatus = "running"
	JobStatusCompleted JobStatus = "completed"
	JobStatusFailed    JobStatus = "failed"
)

// Job represents an analysis job.
type Job struct {
	ID        string
	CreatedAt time.Time
	StartedAt *time.Time
	FinishedAt *time.Time
	Status    JobStatus
	Result    *analyzer.AnalysisResult
	Error     string
	mu        sync.RWMutex
}

// NewJob creates a new job with pending status.
func NewJob(id string) *Job {
	return &Job{
		ID:        id,
		CreatedAt: time.Now(),
		Status:    JobStatusPending,
	}
}

// GetStatus returns the current job status.
func (j *Job) GetStatus() JobStatus {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.Status
}

// SetStatus updates the job status.
func (j *Job) SetStatus(status JobStatus) {
	j.mu.Lock()
	defer j.mu.Unlock()

	j.Status = status

	now := time.Now()
	switch status {
	case JobStatusRunning:
		j.StartedAt = &now
	case JobStatusCompleted, JobStatusFailed:
		j.FinishedAt = &now
	}
}

// SetResult sets the analysis result.
func (j *Job) SetResult(result *analyzer.AnalysisResult) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Result = result
}

// SetError sets the error message.
func (j *Job) SetError(err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err != nil {
		j.Error = err.Error()
	}
}
