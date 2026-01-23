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

	// Copy uploaded content to temp file
	_, err = io.Copy(tmpFile, file)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		http.Error(w, fmt.Sprintf("Failed to save file: %v", err), http.StatusInternalServerError)
		return
	}

	// Seek back to start for reading
	_, err = tmpFile.Seek(0, io.SeekStart)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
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
	// Note: tmpFile will be closed and removed by the goroutine when done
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
	// Ensure cleanup when done
	defer file.Close()
	defer os.Remove(file.Name())

	job.SetStatus(JobStatusRunning)

	// Create parser with fault-tolerant mode enabled
	// Use SimpleParser for better compatibility with active/incomplete binlog files
	p := parser.NewSimpleParser(true)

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
	result.File.ServerVersion = p.GetServerVersion()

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
        .progress-container {
            margin-top: 1.5rem;
            display: none;
        }
        .progress-label {
            display: flex;
            justify-content: space-between;
            margin-bottom: 0.5rem;
            font-size: 0.9rem;
            color: #666;
        }
        .progress-bar {
            width: 100%;
            height: 8px;
            background: #e0e0e0;
            border-radius: 4px;
            overflow: hidden;
        }
        .progress-fill {
            height: 100%;
            background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
            width: 0%;
            transition: width 0.2s;
        }
        .error-message {
            background: #fee;
            color: #c33;
            padding: 1rem;
            border-radius: 6px;
            margin-top: 1rem;
            border-left: 4px solid #c33;
        }
        .file-list {
            margin-top: 1rem;
            max-height: 200px;
            overflow-y: auto;
            border: 1px solid #e0e0e0;
            border-radius: 6px;
            padding: 0.5rem;
            display: none;
        }
        .file-item {
            display: flex;
            justify-content: space-between;
            align-items: center;
            padding: 0.5rem;
            border-bottom: 1px solid #f0f0f0;
            font-size: 0.9rem;
        }
        .file-item:last-child {
            border-bottom: none;
        }
        .file-item .file-name {
            flex: 1;
            overflow: hidden;
            text-overflow: ellipsis;
            white-space: nowrap;
        }
        .file-item .file-size {
            color: #999;
            margin-left: 0.5rem;
        }
        .file-item .file-remove {
            color: #c33;
            cursor: pointer;
            margin-left: 0.5rem;
        }
        .file-item .file-status {
            font-size: 0.8rem;
            margin-left: 0.5rem;
        }
        .file-status.pending { color: #999; }
        .file-status.uploading { color: #667eea; }
        .file-status.uploaded { color: #3498db; }
        .file-status.analyzing { color: #f39c12; }
        .file-status.completed { color: #27ae60; }
        .file-status.failed { color: #c33; }
        .file-progress {
            position: absolute;
            bottom: 0;
            left: 0;
            height: 2px;
            background: #667eea;
            transition: width 0.2s;
        }
        .file-item-wrapper {
            position: relative;
            flex: 1;
            padding-bottom: 2px;
        }
        .result-tabs {
            display: flex;
            gap: 0.5rem;
            margin-bottom: 1rem;
            border-bottom: 1px solid #e0e0e0;
            padding-bottom: 0.5rem;
        }
        .result-tab {
            padding: 0.5rem 1rem;
            background: #f0f0f0;
            border: none;
            border-radius: 4px 4px 0 0;
            cursor: pointer;
            font-size: 0.9rem;
        }
        .result-tab.active {
            background: #667eea;
            color: white;
        }
        .result-summary {
            background: #f8f9ff;
            padding: 1rem;
            border-radius: 6px;
            margin-bottom: 1rem;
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
            <p style="color: #999; font-size: 0.9rem; margin-top: 0.5rem;">MySQL BINLOG files (multiple files supported)</p>
            <input type="file" id="fileInput" accept=".binlog,.000001" multiple />
        </div>

        <div class="file-list" id="fileList"></div>

        <div class="progress-container" id="progressContainer">
            <div class="progress-label">
                <span id="progressText">Uploading...</span>
                <span id="progressPercent">0%</span>
            </div>
            <div class="progress-bar">
                <div class="progress-fill" id="progressFill"></div>
            </div>
        </div>

        <div style="text-align: center; margin-top: 1.5rem;">
            <button id="uploadBtn" class="btn" disabled>Analyze All (0 files)</button>
            <button id="clearBtn" class="btn" style="background: #999; display: none;" onclick="clearFiles()">Clear All</button>
        </div>

        <div id="result" style="margin-top: 1.5rem; display: none;">
            <div class="result-tabs" id="resultTabs"></div>
            <div id="resultContent" style="background: #f5f5f5; padding: 1rem; border-radius: 6px; overflow-x: auto;"></div>
        </div>
    </div>

    <script>
        const fileInput = document.getElementById('fileInput');
        const uploadBtn = document.getElementById('uploadBtn');
        const clearBtn = document.getElementById('clearBtn');
        const result = document.getElementById('result');
        const fileList = document.getElementById('fileList');
        const resultTabs = document.getElementById('resultTabs');
        const resultContent = document.getElementById('resultContent');
        const progressContainer = document.getElementById('progressContainer');
        const progressText = document.getElementById('progressText');
        const progressPercent = document.getElementById('progressPercent');
        const progressFill = document.getElementById('progressFill');

        let fileQueue = [];
        let uploadedJobs = [];  // Store uploaded job IDs
        let results = {};
        let isUploading = false;
        let uploadPhase = true;  // true = upload phase, false = analyze phase

        fileInput.addEventListener('change', (e) => {
            const files = Array.from(e.target.files);
            if (files.length > 0) {
                files.forEach(file => {
                    if (!fileQueue.find(f => f.name === file.name && f.size === file.size)) {
                        fileQueue.push({
                            file: file,
                            status: 'pending',
                            result: null,
                            error: null,
                            uploadProgress: 0
                        });
                    }
                });
                updateFileList();
                updateButtonState();
            }
            // Clear input to allow selecting same files again
            fileInput.value = '';
        });

        function updateFileList() {
            if (fileQueue.length === 0) {
                fileList.style.display = 'none';
                return;
            }

            fileList.style.display = 'block';
            let html = '';
            fileQueue.forEach((item, index) => {
                const statusClass = item.status;
                const statusText = {
                    'pending': '⏳',
                    'uploading': '📤',
                    'uploaded': '☁️',
                    'analyzing': '🔍',
                    'completed': '✅',
                    'failed': '❌'
                }[item.status] || '⏳';

                // Add progress bar for uploading files
                const progressBar = (item.status === 'uploading' && item.uploadProgress > 0)
                    ? '<div class="file-progress" style="width: ' + item.uploadProgress + '%;"></div>'
                    : '';

                html += '<div class="file-item" style="position: relative;">' +
                    '<div class="file-item-wrapper">' +
                    '<span class="file-name">' + escapeHtml(item.file.name) + '</span>' +
                    progressBar +
                    '</div>' +
                    '<span class="file-size">' + formatBytes(item.file.size) + '</span>' +
                    '<span class="file-status ' + statusClass + '">' + statusText + '</span>';
                if (item.status === 'pending') {
                    html += '<span class="file-remove" onclick="removeFile(' + index + ')">✕</span>';
                }
                html += '</div>';
            });
            fileList.innerHTML = html;
        }

        function updateButtonState() {
            const pendingCount = fileQueue.filter(f => f.status === 'pending').length;
            const uploadedCount = uploadedJobs.length;

            if (uploadPhase) {
                // Upload phase
                if (pendingCount > 0 && !isUploading) {
                    uploadBtn.disabled = false;
                    uploadBtn.textContent = 'Upload All (' + fileQueue.length + ' file' + (fileQueue.length > 1 ? 's' : '') + ')';
                    clearBtn.style.display = 'inline-block';
                } else {
                    uploadBtn.disabled = true;
                    uploadBtn.textContent = isUploading ? 'Uploading...' : 'Upload All (' + fileQueue.length + ' file' + (fileQueue.length > 1 ? 's' : '') + ')';
                }
            } else {
                // Analyze phase
                if (uploadedCount > 0 && !isUploading) {
                    uploadBtn.disabled = false;
                    uploadBtn.textContent = 'Analyze All (' + uploadedCount + ' file' + (uploadedCount > 1 ? 's' : '') + ')';
                } else {
                    uploadBtn.disabled = true;
                    uploadBtn.textContent = isUploading ? 'Analyzing...' : 'Analyze All (' + uploadedCount + ' file' + (uploadedCount > 1 ? 's' : '') + ')';
                }
            }
        }

        function removeFile(index) {
            fileQueue.splice(index, 1);
            updateFileList();
            updateButtonState();
        }

        function clearFiles() {
            fileQueue = [];
            uploadedJobs = [];
            results = {};
            uploadPhase = true;
            result.style.display = 'none';
            updateFileList();
            updateButtonState();
        }

        uploadBtn.addEventListener('click', () => {
            if (fileQueue.length === 0 || isUploading) return;
            if (uploadPhase) {
                startUpload();
            } else {
                startAnalyze();
            }
        });

        // Phase 1: Upload all files
        async function startUpload() {
            isUploading = true;
            uploadBtn.disabled = true;
            result.style.display = 'none';
            progressContainer.style.display = 'block';

            uploadedJobs = [];

            for (let i = 0; i < fileQueue.length; i++) {
                const item = fileQueue[i];

                // Update progress
                progressText.textContent = 'Uploading ' + (i + 1) + '/' + fileQueue.length + ': ' + item.file.name;
                progressPercent.textContent = Math.round(((i + 1) / fileQueue.length) * 50) + '%';  // Upload is 50% of total
                progressFill.style.width = progressPercent.textContent;

                item.status = 'uploading';
                updateFileList();

                try {
                    const jobId = await uploadOnly(item.file);
                    item.status = 'uploaded';
                    item.jobId = jobId;
                    uploadedJobs.push({ file: item.file.name, jobId: jobId });
                } catch (error) {
                    item.status = 'failed';
                    item.error = error.message;
                }

                updateFileList();
            }

            // Upload phase complete, switch to analyze phase
            isUploading = false;
            uploadPhase = false;
            progressContainer.style.display = 'none';

            // Check if any uploads succeeded
            if (uploadedJobs.length > 0) {
                alert(uploadedJobs.length + ' file(s) uploaded successfully! Click "Analyze All" to start analysis.');
            }

            updateButtonState();
        }

        // Phase 2: Analyze all uploaded files
        async function startAnalyze() {
            isUploading = true;
            uploadBtn.disabled = true;
            result.style.display = 'none';
            progressContainer.style.display = 'block';

            for (let i = 0; i < uploadedJobs.length; i++) {
                const job = uploadedJobs[i];
                const item = fileQueue.find(f => f.file.name === job.file);

                // Update progress
                progressText.textContent = 'Analyzing ' + (i + 1) + '/' + uploadedJobs.length + ': ' + job.file;
                progressPercent.textContent = Math.round(50 + ((i + 1) / uploadedJobs.length) * 50) + '%';  // 50-100% for analyze
                progressFill.style.width = progressPercent.textContent;

                if (item) {
                    item.status = 'analyzing';
                    updateFileList();
                }

                try {
                    const result = await pollJobResult(job.jobId, job.file);
                    if (item) {
                        item.status = 'completed';
                        item.result = result;
                        results[job.file] = result;
                    }
                } catch (error) {
                    if (item) {
                        item.status = 'failed';
                        item.error = error.message;
                    }
                }

                updateFileList();
            }

            // All done
            isUploading = false;
            progressContainer.style.display = 'none';
            displayResults();
            updateButtonState();
        }

        // Upload only (no polling for result)
        function uploadOnly(file) {
            return new Promise((resolve, reject) => {
                const xhr = new XMLHttpRequest();

                // Upload progress
                xhr.upload.addEventListener('progress', (e) => {
                    if (e.lengthComputable) {
                        const item = fileQueue.find(f => f.file === file);
                        if (item) {
                            const percent = Math.round((e.loaded / e.total) * 100);
                            item.uploadProgress = percent;
                            progressText.textContent = 'Uploading ' + file.name + ': ' + formatBytes(e.loaded) + ' / ' + formatBytes(e.total);
                            updateFileList(); // Update to show file progress bar
                        }
                    }
                });

                xhr.addEventListener('load', () => {
                    if (xhr.status >= 200 && xhr.status < 300) {
                        try {
                            const uploadData = JSON.parse(xhr.responseText);
                            const item = fileQueue.find(f => f.file === file);
                            resolve(uploadData.id);
                        } catch (e) {
                            reject(new Error('Invalid response from server'));
                        }
                    } else {
                        reject(new Error('Upload failed (HTTP ' + xhr.status + ')'));
                    }
                });

                xhr.addEventListener('error', () => {
                    reject(new Error('Network error: Failed to connect to server'));
                });

                xhr.timeout = 60000;
                xhr.addEventListener('timeout', () => {
                    reject(new Error('Upload timeout'));
                });

                const formData = new FormData();
                formData.append('file', file);

                try {
                    xhr.open('POST', '/upload');
                    xhr.send(formData);
                } catch (e) {
                    reject(new Error('Failed to start upload: ' + e.message));
                }
            });
        }

        // Poll job result only
        function pollJobResult(jobId, fileName) {
            return new Promise((resolve, reject) => {
                const maxAttempts = 120;
                let attempts = 0;

                const pollInterval = setInterval(async () => {
                    attempts++;

                    try {
                        const response = await fetch('/jobs/' + jobId, {
                            method: 'GET',
                            headers: { 'Accept': 'application/json' },
                            signal: AbortSignal.timeout(10000)
                        });

                        if (!response.ok) {
                            clearInterval(pollInterval);
                            reject(new Error('Failed to get job status'));
                            return;
                        }

                        const jobData = await response.json();

                        if (jobData.status === 'completed') {
                            clearInterval(pollInterval);
                            resolve(jobData.result);
                        } else if (jobData.status === 'failed') {
                            clearInterval(pollInterval);
                            reject(new Error(jobData.error || 'Analysis failed'));
                        } else if (attempts >= maxAttempts) {
                            clearInterval(pollInterval);
                            reject(new Error('Analysis timeout'));
                        }
                    } catch (error) {
                        clearInterval(pollInterval);
                        if (error.name === 'AbortError') {
                            reject(new Error('Request timeout'));
                        } else {
                            reject(new Error('Network error: ' + error.message));
                        }
                    }
                }, 1000);
            });
        }

        function displayResults() {
            if (Object.keys(results).length === 0) {
                result.style.display = 'none';
                return;
            }

            result.style.display = 'block';

            // Create tabs
            let tabsHtml = '<button class="result-tab active" onclick="showResult(\'summary\')">Summary (' + Object.keys(results).length + ')</button>';
            Object.keys(results).forEach(fileName => {
                const safeName = fileName.replace(/'/g, "\\'");
                tabsHtml += '<button class="result-tab" onclick="showResult(\'' + safeName + '\')">' + fileName + '</button>';
            });
            resultTabs.innerHTML = tabsHtml;

            // Show summary by default
            showResult('summary');
        }

        function showResult(fileName) {
            // Update active tab
            document.querySelectorAll('.result-tab').forEach(tab => tab.classList.remove('active'));
            event.target.classList.add('active');

            if (fileName === 'summary') {
                displaySummary();
            } else {
                displaySingleResult(fileName);
            }
        }

        function displaySummary() {
            let html = '<div class="result-summary">';
            html += '<h3>Analysis Summary</h3>';
            html += '<table border="1" cellpadding="5" style="border-collapse: collapse; width: 100%;">';
            html += '<tr><th>File</th><th>Size</th><th>Events</th><th>Version</th><th>Status</th></tr>';

            Object.entries(results).forEach(([fileName, result]) => {
                const hasWarnings = (result.Transactions.LongTransactions?.length || 0) + (result.Transactions.LargeTransactions?.length || 0);
                const status = hasWarnings > 0 ? '⚠️ Warnings' : '✅ OK';
                const statusColor = hasWarnings > 0 ? 'color: #f39c12;' : 'color: #27ae60;';
                const safeName = fileName.replace(/'/g, "\\'");

                html += '<tr>';
                html += '<td><a href="#" onclick="showResult(\'' + safeName + '\'); return false;">' + fileName + '</a></td>';
                html += '<td>' + formatBytes(result.File.Size) + '</td>';
                html += '<td>' + (result.File.EventCount || 0) + '</td>';
                html += '<td>' + (result.File.ServerVersion || 'N/A') + '</td>';
                html += '<td style="' + statusColor + '">' + status + ' (' + hasWarnings + ')</td>';
                html += '</tr>';
            });

            html += '</table>';
            html += '</div>';
            resultContent.innerHTML = html;
        }

        function displaySingleResult(fileName) {
            const result = results[fileName];
            if (!result) return;

            let html = '<div style="text-align: left; font-size: 0.9rem;">';
            html += '<h4>File: ' + result.File.Path + '</h4>';
            html += '<p><strong>Size:</strong> ' + formatBytes(result.File.Size) + '</p>';
            if (result.File.ServerVersion) {
                html += '<p><strong>Version:</strong> ' + result.File.ServerVersion + '</p>';
            }
            html += '<p><strong>Time Range:</strong> ' + result.File.StartTime + ' - ' + result.File.EndTime + '</p>';

            // Long Transactions
            html += '<h4>Long Transactions</h4>';
            const longTx = result.Transactions.LongTransactions || [];
            if (longTx.length === 0) {
                html += '<p>OK: No long transactions found (threshold: ' + formatDuration(result.Transactions.LongTransactionThreshold) + ')</p>';
            } else {
                html += '<p>WARNING: Found ' + longTx.length + ' long transaction(s)</p>';
                html += '<table border="1" cellpadding="5" style="border-collapse: collapse; font-size: 0.85rem;">';
                html += '<tr><th>Start Pos</th><th>Stop Pos</th><th>Duration</th><th>Rows</th><th>Size</th><th>Table</th></tr>';
                longTx.forEach(tx => {
                    html += '<tr>';
                    html += '<td>' + tx.BeginPosition + '</td>';
                    html += '<td>' + (tx.EndPosition || 'N/A') + '</td>';
                    html += '<td>' + formatDuration(tx.Duration) + '</td>';
                    html += '<td>' + tx.Rows + '</td>';
                    html += '<td>' + formatBytes(tx.Size) + '</td>';
                    html += '<td>' + (tx.TableName || 'N/A') + (tx.OperationType ? ' (' + tx.OperationType + ')' : '') + '</td>';
                    html += '</tr>';
                });
                html += '</table>';
            }

            // Large Transactions
            html += '<h4>Large Transactions</h4>';
            const largeTx = result.Transactions.LargeTransactions || [];
            if (largeTx.length === 0) {
                html += '<p>OK: No large transactions found (threshold: >' + formatNumber(result.Transactions.LargeTxRowsThreshold) + ' rows or >' + formatBytes(result.Transactions.LargeTxSizeThreshold) + ')</p>';
            } else {
                html += '<p>WARNING: Found ' + largeTx.length + ' large transaction(s)</p>';
                html += '<table border="1" cellpadding="5" style="border-collapse: collapse; font-size: 0.85rem;">';
                html += '<tr><th>Start Pos</th><th>Stop Pos</th><th>Rows</th><th>Size</th><th>Reason</th><th>Table</th></tr>';
                largeTx.forEach(tx => {
                    html += '<tr>';
                    html += '<td>' + tx.BeginPosition + '</td>';
                    html += '<td>' + (tx.EndPosition || 'N/A') + '</td>';
                    html += '<td>' + tx.Rows + '</td>';
                    html += '<td>' + formatBytes(tx.Size) + '</td>';
                    html += '<td><strong>' + tx.Reason + '</strong></td>';
                    html += '<td>' + (tx.TableName || 'N/A') + (tx.OperationType ? ' (' + tx.OperationType + ')' : '') + '</td>';
                    html += '</tr>';
                });
                html += '</table>';
            }

            // Per-Table Statistics
            html += '<h4>Per-Table Statistics</h4>';
            const tables = result.Tables || [];
            if (tables.length === 0) {
                html += '<p>No table data available</p>';
            } else {
                html += '<table border="1" cellpadding="5" style="border-collapse: collapse; font-size: 0.85rem;">';
                html += '<tr><th>Table</th><th>Size</th><th>Events</th><th>Rows</th></tr>';
                tables.slice(0, 10).forEach(tbl => {
                    html += '<tr>';
                    html += '<td>' + tbl.Table + '</td>';
                    html += '<td>' + formatBytes(tbl.TotalSize) + '</td>';
                    html += '<td>' + tbl.EventCount + '</td>';
                    html += '<td>' + formatNumberWithCommas(tbl.TotalRows) + '</td>';
                    html += '</tr>';
                });
                html += '</table>';
            }

            // Generation Speed
            html += '<h4>Generation Speed</h4>';
            html += '<p>- <strong>Overall:</strong> ' + formatBytes(result.Speed.Overall.BytesPerSecond) + '/s, ' + result.Speed.Overall.EventsPerSecond.toFixed(2) + ' events/s</p>';
            if (result.Speed.Overall.MinBytesPerSec > 0 || result.Speed.Overall.MaxBytesPerSec > 0) {
                html += '<p>- <strong>Min:</strong> ' + formatBytes(result.Speed.Overall.MinBytesPerSec) + '/s, ' + result.Speed.Overall.MinEventsPerSec.toFixed(2) + ' events/s (business low period)</p>';
                html += '<p>- <strong>Max:</strong> ' + formatBytes(result.Speed.Overall.MaxBytesPerSec) + '/s, ' + result.Speed.Overall.MaxEventsPerSec.toFixed(2) + ' events/s (business peak period)</p>';
            }

            const segments = result.Speed.Segments || [];
            if (segments.length > 0) {
                html += '<h4>Time Segments</h4>';
                html += '<table border="1" cellpadding="5" style="border-collapse: collapse; font-size: 0.85rem;">';
                html += '<tr><th>Time Range</th><th>Duration</th><th>Total</th><th>Bytes/s</th><th>Events/s</th><th>Peak</th></tr>';
                segments.forEach(seg => {
                    const start = new Date(seg.StartTime);
                    const end = new Date(seg.EndTime);
                    html += '<tr>';
                    html += '<td>' + start.toLocaleTimeString() + ' - ' + end.toLocaleTimeString() + '</td>';
                    html += '<td>' + formatDuration(seg.Duration) + '</td>';
                    html += '<td>' + formatBytes(seg.TotalBytes) + '</td>';
                    html += '<td>' + formatBytes(seg.BytesPerSecond) + '</td>';
                    html += '<td>' + seg.EventsPerSecond.toFixed(1) + '</td>';
                    html += '<td>' + (seg.IsPeak ? '<span style="color: red; font-weight: bold;">*</span>' : '') + '</td>';
                    html += '</tr>';
                });
                html += '</table>';
                html += '<p style="font-size: 0.8rem; color: #666;">* = Peak segment (above average)</p>';
            }

            html += '</div>';
            resultContent.innerHTML = html;
        }

        function formatBytes(bytes) {
            if (typeof bytes === 'string') return bytes;
            if (bytes < 1024) return bytes + ' B';
            if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
            if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
            return (bytes / (1024 * 1024 * 1024)).toFixed(1) + ' GB';
        }

        function formatDuration(nanos) {
            const seconds = nanos / 1e9;
            if (seconds < 60) return seconds.toFixed(0) + 's';
            if (seconds < 3600) return (seconds / 60).toFixed(0) + 'm' + (seconds % 60).toFixed(0) + 's';
            return Math.floor(seconds / 3600) + 'h' + Math.floor((seconds % 3600) / 60) + 'm';
        }

        function formatNumber(num) {
            if (num < 1000) return num.toString();
            if (num < 1000000) return (num / 1000).toFixed(1) + 'K';
            if (num < 1000000000) return (num / 1000000).toFixed(1) + 'M';
            return (num / 1000000000).toFixed(1) + 'G';
        }

        function formatNumberWithCommas(num) {
            return num.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ',');
        }

        function escapeHtml(text) {
            const div = document.createElement('div');
            div.textContent = text;
            return div.innerHTML;
        }
    </script>
</body>
</html>
`
