// Package web provides HTTP server functionality for the GoBinlog dashboard.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

// Server represents the HTTP server.
type Server struct {
	config   *config.Config
	jobs     map[string]*Job
	jobsMu   sync.RWMutex
	server   *http.Server
}

// Parser interface for binlog parsing.
type Parser interface{}

// Analyzer interface for binlog analysis.
type Analyzer interface{}

// Converter interface for report conversion.
type Converter interface{}

// NewServer creates a new HTTP server.
func NewServer(cfg *config.Config) WebServer {
	return &Server{
		config: cfg,
		jobs:   make(map[string]*Job),
	}
}

// ListenAndServe starts the HTTP server.
func (s *Server) ListenAndServe(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.config.Web.Host, s.config.Web.Port)

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.HandleIndex)
	mux.HandleFunc("/health", s.HandleHealth)
	mux.HandleFunc("/upload", s.HandleUpload)
	mux.HandleFunc("/jobs/", s.HandleResult)

	s.server = &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Wait for context cancellation or server error
	select {
	case <-ctx.Done():
		// Shutdown server gracefully
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
		return nil
	case err := <-errChan:
		return err
	}
}

// HandleIndex handles the index page.
func (s *Server) HandleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(indexHTML))
}

// HandleHealth handles health check requests.
func (s *Server) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}

// HandleUpload handles file upload requests.
func (s *Server) HandleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse multipart form (max 100MB)
	err := r.ParseMultipartForm(100 << 20)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to parse form: %v", err), http.StatusBadRequest)
		return
	}

	// Get uploaded file
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get file: %v", err), http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Create a temporary file to store uploaded content
	tmpFile, err := os.CreateTemp("", "gobinlog-*.binlog")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create temp file: %v", err), http.StatusInternalServerError)
		return
	}
	defer os.Remove(tmpFile.Name())
	defer tmpFile.Close()

	// Copy uploaded content to temp file
	_, err = io.Copy(tmpFile, file)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to save file: %v", err), http.StatusInternalServerError)
		return
	}

	// Seek back to start for reading
	_, err = tmpFile.Seek(0, io.SeekStart)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to seek file: %v", err), http.StatusInternalServerError)
		return
	}

	// Create job
	jobID := generateJobID()
	job := NewJob(jobID)

	// Store job
	s.jobsMu.Lock()
	s.jobs[jobID] = job
	s.jobsMu.Unlock()

	// Run analysis in background
	go s.analyzeFile(context.Background(), job, tmpFile, header.Filename)

	// Return job ID
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"id":       jobID,
		"filename": header.Filename,
		"status":   "pending",
	})
}

// HandleResult handles job result requests.
func (s *Server) HandleResult(w http.ResponseWriter, r *http.Request) {
	// Extract job ID from path
	// Path format: /jobs/{jobID}
	path := r.URL.Path
	if !strings.HasPrefix(path, "/jobs/") {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	jobID := strings.TrimPrefix(path, "/jobs/")
	if jobID == "" {
		http.Error(w, "Job ID required", http.StatusBadRequest)
		return
	}

	// Get job
	s.jobsMu.RLock()
	job, exists := s.jobs[jobID]
	s.jobsMu.RUnlock()

	if !exists {
		http.Error(w, "Job not found", http.StatusNotFound)
		return
	}

	// Return job status and result
	w.Header().Set("Content-Type", "application/json")

	if job.GetStatus() == JobStatusCompleted && job.Result != nil {
		// Return full result
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":     job.ID,
			"status": "completed",
			"result": job.Result,
		})
	} else if job.GetStatus() == JobStatusFailed {
		// Return error
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"id":     job.ID,
			"status": "failed",
			"error":  job.Error,
		})
	} else {
		// Return pending/running status
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]string{
			"id":     job.ID,
			"status": string(job.GetStatus()),
		})
	}
}

// analyzeFile performs the actual analysis on the uploaded file.
func (s *Server) analyzeFile(ctx context.Context, job *Job, file *os.File, filename string) {
	job.SetStatus(JobStatusRunning)

	// Create parser
	p := parser.NewParser()

	// Parse events
	events, err := p.Parse(ctx, file)
	if err != nil {
		job.SetError(fmt.Errorf("failed to parse binlog: %w", err))
		job.SetStatus(JobStatusFailed)
		return
	}

	// Parse transactions
	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		job.SetError(fmt.Errorf("failed to seek file: %w", err))
		job.SetStatus(JobStatusFailed)
		return
	}

	transactions, err := p.ParseTransactions(ctx, file)
	if err != nil {
		job.SetError(fmt.Errorf("failed to parse transactions: %w", err))
		job.SetStatus(JobStatusFailed)
		return
	}

	// Configure analyzer
	analyzerCfg := analyzer.Config{
		LongTransactionThreshold: s.config.Thresholds.LongTransaction,
		LargeTransactionRows:     s.config.Thresholds.LargeTransactionRows,
		LargeTransactionSize:     s.config.Thresholds.LargeTransactionSize,
		SpeedWindowSize:          s.config.Speed.WindowSize,
		SpeedPeakThreshold:       s.config.Speed.PeakThreshold,
	}
	a := analyzer.NewAnalyzer(analyzerCfg)

	// Analyze
	result, err := a.Analyze(ctx, events, transactions)
	if err != nil {
		job.SetError(fmt.Errorf("analysis failed: %w", err))
		job.SetStatus(JobStatusFailed)
		return
	}

	// Set file info
	result.File.Path = filename

	fileInfo, _ := file.Stat()
	if fileInfo != nil {
		result.File.Size = uint64(fileInfo.Size())
	}

	// Store result
	job.SetResult(result)
	job.SetStatus(JobStatusCompleted)
}

// generateJobID generates a unique job ID.
func generateJobID() string {
	return fmt.Sprintf("job-%d", time.Now().UnixNano())
}

// WebServer interface for the web server.
type WebServer interface {
	ListenAndServe(ctx context.Context) error
}

// indexHTML is the embedded index page HTML.
const indexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>GoBinlog - MySQL Binlog Analysis Tool</title>
    <style>
        * { margin: 0; padding: 0; box-sizing: border-box; }
        body {
            font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            min-height: 100vh;
            display: flex;
            align-items: center;
            justify-content: center;
        }
        .container {
            background: white;
            padding: 2rem;
            border-radius: 12px;
            box-shadow: 0 20px 60px rgba(0,0,0,0.3);
            max-width: 600px;
            width: 100%;
        }
        h1 {
            color: #333;
            margin-bottom: 0.5rem;
        }
        .subtitle {
            color: #666;
            margin-bottom: 2rem;
        }
        .upload-area {
            border: 2px dashed #667eea;
            border-radius: 8px;
            padding: 3rem;
            text-align: center;
            cursor: pointer;
            transition: all 0.3s;
        }
        .upload-area:hover {
            background: #f8f9ff;
            border-color: #764ba2;
        }
        .upload-icon {
            font-size: 3rem;
            margin-bottom: 1rem;
        }
        input[type="file"] {
            display: none;
        }
        .btn {
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            color: white;
            border: none;
            padding: 0.75rem 2rem;
            border-radius: 6px;
            font-size: 1rem;
            cursor: pointer;
            transition: transform 0.2s;
        }
        .btn:hover {
            transform: translateY(-2px);
        }
        .btn:disabled {
            opacity: 0.6;
            cursor: not-allowed;
        }
    </style>
</head>
<body>
    <div class="container">
        <h1>GoBinlog</h1>
        <p class="subtitle">MySQL Binlog Analysis Tool</p>

        <div class="upload-area" onclick="document.getElementById('fileInput').click()">
            <div class="upload-icon">📁</div>
            <p>Click to upload or drag and drop</p>
            <p style="color: #999; font-size: 0.9rem; margin-top: 0.5rem;">MySQL BINLOG files</p>
            <input type="file" id="fileInput" accept=".binlog,.000001" />
        </div>

        <div style="text-align: center; margin-top: 1.5rem;">
            <button id="uploadBtn" class="btn" disabled>Analyze</button>
        </div>

        <div id="result" style="margin-top: 1.5rem; display: none;">
            <h3>Analysis Result</h3>
            <pre id="resultContent" style="background: #f5f5f5; padding: 1rem; border-radius: 6px; overflow-x: auto;"></pre>
        </div>
    </div>

    <script>
        const fileInput = document.getElementById('fileInput');
        const uploadBtn = document.getElementById('uploadBtn');
        const result = document.getElementById('result');
        const resultContent = document.getElementById('resultContent');
        let selectedFile = null;

        fileInput.addEventListener('change', (e) => {
            if (e.target.files.length > 0) {
                selectedFile = e.target.files[0];
                uploadBtn.disabled = false;
                uploadBtn.textContent = 'Analyze ' + selectedFile.name;
            }
        });

        uploadBtn.addEventListener('click', async () => {
            if (!selectedFile) return;

            uploadBtn.disabled = true;
            uploadBtn.textContent = 'Uploading...';

            const formData = new FormData();
            formData.append('file', selectedFile);

            try {
                const response = await fetch('/upload', {
                    method: 'POST',
                    body: formData
                });

                if (response.ok) {
                    const data = await response.json();
                    result.style.display = 'block';
                    resultContent.textContent = JSON.stringify(data, null, 2);
                } else {
                    alert('Upload failed: ' + response.statusText);
                }
            } catch (error) {
                alert('Error: ' + error.message);
            } finally {
                uploadBtn.disabled = false;
                uploadBtn.textContent = 'Analyze ' + selectedFile.name;
            }
        });
    </script>
</body>
</html>
`
