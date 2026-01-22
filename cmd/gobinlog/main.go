// Package main provides the CLI entry point for GoBinlog.
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
	"github.com/whhaicheng-sketch/GoBinlog/internal/cli"
	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
	"github.com/whhaicheng-sketch/GoBinlog/internal/converter"
	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
)

func main() {
	// Parse command-line flags
	flags, err := cli.ParseFlags(os.Args)
	if err != nil {
		log.Fatalf("Error parsing flags: %v", err)
	}

	// Load configuration
	cfg, err := config.LoadDefault()
	if err != nil {
		log.Fatalf("Error loading config: %v", err)
	}

	// Merge flags with config
	cfg = cfg.MergeFlags(flags)

	// Create parser
	p := parser.NewParser()

	// Create analyzer configuration
	analyzerCfg := analyzer.Config{
		LongTransactionThreshold: cfg.Thresholds.LongTransaction,
		LargeTransactionRows:     cfg.Thresholds.LargeTransactionRows,
		LargeTransactionSize:     cfg.Thresholds.LargeTransactionSize,
		SpeedWindowSize:          cfg.Speed.WindowSize,
		SpeedPeakThreshold:       cfg.Speed.PeakThreshold,
	}
	a := analyzer.NewAnalyzer(analyzerCfg)

	// Create converter factory function (creates converter based on format)
	createConverter := func(format converter.Format) (converter.Converter, error) {
		return converter.NewConverter(format)
	}

	// Create CLI
	c := cli.NewCLI(cfg, os.Stdout, os.Stderr)

	// Register commands
	c.RegisterCommand(cli.NewAnalyzeCommand(cfg, p, a, createConverter))
	c.RegisterCommand(cli.NewServeCommand(cfg, a, nil))
	c.RegisterCommand(cli.NewVersionCommand(os.Stdout))

	// Run CLI
	if err := c.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
