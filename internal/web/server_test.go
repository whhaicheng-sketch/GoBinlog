// Package web provides HTTP server functionality for the GoBinlog dashboard.
package web

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
)

// TestServerStruct tests the Server structure.
func TestServerStruct(t *testing.T) {
	tests := []struct {
		name     string
		cfg      *config.Config
		wantPort int
		wantHost string
	}{
		{
			name: "default config",
			cfg: &config.Config{
				Web: config.WebConfig{
					Port: 8080,
					Host: "0.0.0.0",
				},
			},
			wantPort: 8080,
			wantHost: "0.0.0.0",
		},
		{
			name: "custom port",
			cfg: &config.Config{
				Web: config.WebConfig{
					Port: 9000,
					Host: "localhost",
				},
			},
			wantPort: 9000,
			wantHost: "localhost",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := NewServer(tt.cfg, nil, nil, nil)
			if srv == nil {
				t.Fatal("NewServer() returned nil")
			}

			server, ok := srv.(*Server)
			if !ok {
				t.Fatal("NewServer() did not return *Server type")
			}

			if server.config.Web.Port != tt.wantPort {
				t.Errorf("Port = %d, want %d", server.config.Web.Port, tt.wantPort)
			}

			if server.config.Web.Host != tt.wantHost {
				t.Errorf("Host = %s, want %s", server.config.Web.Host, tt.wantHost)
			}
		})
	}
}

// TestNewServer tests the NewServer constructor.
func TestNewServer(t *testing.T) {
	cfg := &config.Config{
		Web: config.WebConfig{
			Port: 8080,
			Host: "0.0.0.0",
		},
	}

	srv := NewServer(cfg, nil, nil, nil)
	if srv == nil {
		t.Error("NewServer() returned nil")
	}

	server, ok := srv.(*Server)
	if !ok {
		t.Fatal("NewServer() did not return *Server type")
	}

	if server.config == nil {
		t.Error("server.config is nil")
	}

	if server.jobs == nil {
		t.Error("server.jobs map is not initialized")
	}
}

// TestListenAndServe tests the ListenAndServe method.
func TestListenAndServe(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *config.Config
		wantErr bool
	}{
		{
			name: "valid config",
			cfg: &config.Config{
				Web: config.WebConfig{
					Port: 0, // Use random port for testing
					Host: "localhost",
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := NewServer(tt.cfg, nil, nil, nil)

			// Start server in background
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()

			errChan := make(chan error, 1)
			go func() {
				errChan <- srv.ListenAndServe(ctx)
			}()

			// Give server time to start
			time.Sleep(10 * time.Millisecond)

			// Wait for context cancellation
			select {
			case err := <-errChan:
				if tt.wantErr && err == nil {
					t.Error("ListenAndServe() expected error, got nil")
				}
				if !tt.wantErr && err != nil && err != http.ErrServerClosed {
					t.Errorf("ListenAndServe() unexpected error: %v", err)
				}
			case <-ctx.Done():
			}
		})
	}
}
