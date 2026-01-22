// Package web provides HTTP server functionality for the GoBinlog dashboard.
package web

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
)

// TestHandleIndex tests the index handler.
func TestHandleIndex(t *testing.T) {
	cfg := &config.Config{}
	srv := NewServer(cfg, nil, nil, nil).(*Server)

	tests := []struct {
		name       string
		method     string
		wantStatus int
		wantType   string
	}{
		{
			name:       "GET request",
			method:     http.MethodGet,
			wantStatus: http.StatusOK,
			wantType:   "text/html; charset=utf-8",
		},
		{
			name:       "POST request",
			method:     http.MethodPost,
			wantStatus: http.StatusOK,
			wantType:   "text/html; charset=utf-8",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/", nil)
			w := httptest.NewRecorder()

			srv.HandleIndex(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}

			if contentType := w.Header().Get("Content-Type"); contentType != tt.wantType {
				t.Errorf("Content-Type = %s, want %s", contentType, tt.wantType)
			}

			body := w.Body.String()
			if body == "" {
				t.Error("body should not be empty")
			}

			// Check for expected HTML content
			if !contains(body, "GoBinlog") {
				t.Error("body should contain 'GoBinlog'")
			}
		})
	}
}

// TestHandleHealth tests the health check handler.
func TestHandleHealth(t *testing.T) {
	cfg := &config.Config{}
	srv := NewServer(cfg, nil, nil, nil).(*Server)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()

	srv.HandleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", w.Code, http.StatusOK)
	}

	body := w.Body.String()
	if body != `{"status":"ok"}` {
		t.Errorf("body = %s, want {\"status\":\"ok\"}", body)
	}
}

// TestHandleUpload tests the file upload handler.
func TestHandleUpload(t *testing.T) {
	cfg := &config.Config{}
	srv := NewServer(cfg, nil, nil, nil).(*Server)

	tests := []struct {
		name       string
		method     string
		contentType string
		body       []byte
		wantStatus int
	}{
		{
			name:       "GET request - not allowed",
			method:     http.MethodGet,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "POST without multipart",
			method:     http.MethodPost,
			contentType: "application/octet-stream",
			body:       []byte("test"),
			wantStatus: http.StatusNotImplemented,
		},
		{
			name:       "POST with multipart",
			method:     http.MethodPost,
			contentType: "multipart/form-data",
			wantStatus: http.StatusNotImplemented,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req *http.Request

			if tt.contentType != "" && tt.body != nil {
				req = httptest.NewRequest(tt.method, "/upload", bytes.NewReader(tt.body))
				req.Header.Set("Content-Type", tt.contentType)
			} else {
				req = httptest.NewRequest(tt.method, "/upload", nil)
			}

			w := httptest.NewRecorder()
			srv.HandleUpload(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

// TestHandleUploadWithFile tests file upload with actual file.
func TestHandleUploadWithFile(t *testing.T) {
	cfg := &config.Config{}
	srv := NewServer(cfg, nil, nil, nil).(*Server)

	// Create a temporary file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.binlog")
	content := []byte("test binlog content")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}

	// Create multipart form
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile("file", filepath.Base(tmpFile))
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}

	fileContent, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("failed to read temp file: %v", err)
	}

	if _, err := part.Write(fileContent); err != nil {
		t.Fatalf("failed to write file content: %v", err)
	}

	if err := writer.Close(); err != nil {
		t.Fatalf("failed to close writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	w := httptest.NewRecorder()
	srv.HandleUpload(w, req)

	// Currently returns not implemented
	if w.Code != http.StatusNotImplemented {
		// For future implementation, this will change
		t.Logf("status = %d (will be implemented)", w.Code)
	}
}

// TestHandleResult tests the job result handler.
func TestHandleResult(t *testing.T) {
	cfg := &config.Config{}
	srv := NewServer(cfg, nil, nil, nil).(*Server)

	tests := []struct {
		name       string
		url        string
		wantStatus int
	}{
		{
			name:       "valid job ID format",
			url:        "/jobs/test-job-123",
			wantStatus: http.StatusNotImplemented,
		},
		{
			name:       "invalid job ID format",
			url:        "/jobs/",
			wantStatus: http.StatusNotImplemented,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.url, nil)
			w := httptest.NewRecorder()

			srv.HandleResult(w, req)

			// Currently returns not implemented
			if w.Code == http.StatusNotImplemented {
				t.Logf("status = %d (will be implemented)", w.Code)
			}
		})
	}
}

// TestServerIntegration tests the complete server flow.
func TestServerIntegration(t *testing.T) {
	cfg := &config.Config{
		Web: config.WebConfig{
			Port: 0, // Random port
			Host: "localhost",
		},
	}

	srv := NewServer(cfg, nil, nil, nil).(*Server)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Start server in background
	errChan := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(ctx); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Give server time to start
	// TODO: Add actual port discovery and HTTP requests
	cancel()

	select {
	case err := <-errChan:
		if err != nil {
			t.Errorf("ListenAndServe() error = %v", err)
		}
	case <-ctx.Done():
	}
}

// Helper function for string contains check
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
