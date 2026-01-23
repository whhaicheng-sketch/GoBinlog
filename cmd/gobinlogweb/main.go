// Package main provides the web dashboard entry point for GoBinlog.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
	"github.com/whhaicheng-sketch/GoBinlog/internal/web"
)

func main() {
	// Command-line flags
	configPath := flag.String("c", "", "Configuration file path")
	flag.Parse()

	// Load configuration
	var cfg *config.Config
	var err error

	if *configPath != "" {
		cfg, err = config.Load(*configPath)
	} else {
		cfg, err = config.LoadDefault()
	}

	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// Create web server
	srv := web.NewServer(cfg)

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Shutting down...")
		cancel()
	}()

	// Start server
	addr := fmt.Sprintf("%s:%d", cfg.Web.Host, cfg.Web.Port)
	log.Printf("Starting GoBinlog web server on %s", addr)

	if err := srv.ListenAndServe(ctx); err != nil {
		log.Fatalf("Server error: %v", err)
	}

	log.Println("Server stopped")
}
