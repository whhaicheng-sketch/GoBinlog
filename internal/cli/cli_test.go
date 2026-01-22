// Package cli provides command-line interface functionality.
package cli

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
	"github.com/whhaicheng-sketch/GoBinlog/internal/converter"
	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

// TestCLI tests the CLI structure.
func TestCLI(t *testing.T) {
	tests := []struct {
		name     string
		cfg      *config.Config
		commands []Command
	}{
		{
			name:     "cli with commands",
			cfg:      &config.Config{},
			commands: []Command{
				&mockCommand{name: "analyze"},
				&mockCommand{name: "serve"},
				&mockCommand{name: "version"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout := &bytes.Buffer{}
			cli := NewCLI(tt.cfg, stdout, stdout)

			// Register commands
			for _, cmd := range tt.commands {
				cli.RegisterCommand(cmd)
			}

			if cli == nil {
				t.Error("CLI should not be nil")
			}
		})
	}
}

// TestCLIRegisterCommand tests command registration.
func TestCLIRegisterCommand(t *testing.T) {
	cfg := &config.Config{}
	cli := NewCLI(cfg, nil, nil)

	cmd := &mockCommand{name: "test"}
	cli.RegisterCommand(cmd)

	// Command should be registered (implementation detail)
	// This is a basic smoke test
}

// TestCLIRun tests command routing.
func TestCLIRun(t *testing.T) {
	cfg := &config.Config{}
	stdout := &bytes.Buffer{}
	cli := NewCLI(cfg, stdout, stdout)

	// Register a simple command
	cmd := &mockCommand{
		name: "test",
		runFunc: func(ctx context.Context, args []string) error {
			return nil
		},
	}
	cli.RegisterCommand(cmd)

	// Run the test command
	err := cli.Run(context.Background(), []string{"test"})
	if err != nil {
		t.Errorf("Run() error = %v", err)
	}
}

// TestCommandInterface tests the Command interface.
func TestCommandInterface(t *testing.T) {
	cmd := &mockCommand{
		name: "test",
	}

	if cmd.Name() != "test" {
		t.Errorf("Name() = %s, want test", cmd.Name())
	}

	if cmd.Description() == "" {
		// Description is optional for mock
		t.Log("Description() is empty (OK for mock)")
	}
}

// TestAnalyzeCommand tests the analyze command implementation.
func TestAnalyzeCommand(t *testing.T) {
	// Mock dependencies
	cfg := &config.Config{
		Thresholds: config.ThresholdConfig{
			LongTransaction:     60 * time.Second,
			LargeTransactionRows: 10000,
			LargeTransactionSize: 10 * 1024 * 1024,
		},
	}

	// Create real parser and analyzer
	p := parser.NewParser()
	analyzerCfg := analyzer.Config{
		LongTransactionThreshold: cfg.Thresholds.LongTransaction,
		LargeTransactionRows:     cfg.Thresholds.LargeTransactionRows,
		LargeTransactionSize:     cfg.Thresholds.LargeTransactionSize,
		SpeedWindowSize:          cfg.Speed.WindowSize,
		SpeedPeakThreshold:       cfg.Speed.PeakThreshold,
	}
	a := analyzer.NewAnalyzer(analyzerCfg)

	// Create converter factory
	convFactory := func(format converter.Format) (converter.Converter, error) {
		return converter.NewConverter(format)
	}

	cmd := NewAnalyzeCommand(cfg, p, a, convFactory)

	if cmd == nil {
		t.Error("NewAnalyzeCommand() returned nil")
	}

	if cmd.Name() != "analyze" {
		t.Errorf("Name() = %s, want analyze", cmd.Name())
	}

	// Test description
	if cmd.Description() == "" {
		t.Error("Description() should not be empty")
	}
}

// TestServeCommand tests the serve command implementation.
func TestServeCommand(t *testing.T) {
	cfg := &config.Config{
		Web: config.WebConfig{
			Port: 8080,
			Host: "0.0.0.0",
		},
	}

	// Create analyzer
	analyzerCfg := analyzer.Config{
		LongTransactionThreshold: cfg.Thresholds.LongTransaction,
		LargeTransactionRows:     cfg.Thresholds.LargeTransactionRows,
		LargeTransactionSize:     cfg.Thresholds.LargeTransactionSize,
		SpeedWindowSize:          cfg.Speed.WindowSize,
		SpeedPeakThreshold:       cfg.Speed.PeakThreshold,
	}
	a := analyzer.NewAnalyzer(analyzerCfg)

	cmd := NewServeCommand(cfg, a, nil)

	if cmd == nil {
		t.Error("NewServeCommand() returned nil")
	}

	if cmd.Name() != "serve" {
		t.Errorf("Name() = %s, want serve", cmd.Name())
	}

	// Test description
	if cmd.Description() == "" {
		t.Error("Description() should not be empty")
	}
}

// TestVersionCommand tests the version command implementation.
func TestVersionCommand(t *testing.T) {
	stdout := &bytes.Buffer{}
	cmd := NewVersionCommand(stdout)

	if cmd == nil {
		t.Error("NewVersionCommand() returned nil")
	}

	if cmd.Name() != "version" {
		t.Errorf("Name() = %s, want version", cmd.Name())
	}

	// Test execution
	err := cmd.Run(context.Background(), []string{"version"})

	if err != nil {
		t.Errorf("Run() error = %v", err)
	}

	if stdout.Len() == 0 {
		t.Error("Version output should not be empty")
	}

	output := stdout.String()
	if !contains(output, "GoBinlog") && !contains(output, "gobinlog") {
		t.Error("Version output should contain tool name")
	}
}

// TestAnalyzeCommandExitCode tests exit code semantics.
func TestAnalyzeCommandExitCode(t *testing.T) {
	// TODO: Test exit codes
	// 0 = normal, no warnings
	// 1 = error
	// 2 = normal, but has warnings
	t.Skip("TODO: Implement exit code tests")
}

// Helper function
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

// Mock implementations for testing

type mockCommand struct {
	name     string
	runFunc  func(context.Context, []string) error
	descFunc func() string
}

func (m *mockCommand) Run(ctx context.Context, args []string) error {
	if m.runFunc != nil {
		return m.runFunc(ctx, args)
	}
	return nil
}

func (m *mockCommand) Name() string {
	return m.name
}

func (m *mockCommand) Description() string {
	if m.descFunc != nil {
		return m.descFunc()
	}
	return "mock command"
}
