// Package main provides the CLI entry point for GoBinlog.
package main

import (
	"context"
	"flag"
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
	// Define global flags
	faultTolerant := flag.Bool("fault-tolerant", false, "Enable fault-tolerant parsing for active/incomplete binlog files")
	showHelp := flag.Bool("help", false, "Show help message")
	showHelpShort := flag.Bool("h", false, "Show help message")

	// Parse command-line flags
	flag.Parse()

	// Check if help is requested
	if *showHelp || *showHelpShort {
		printMainHelp()
		os.Exit(0)
	}

	// Get remaining args after flag parsing
	args := flag.Args()

	// If no args provided, show help
	if len(args) == 0 {
		printMainHelp()
		os.Exit(0)
	}

	// Build args list for CLI parsing:
	// argv[0] + remaining args after flag parsing
	cliArgs := append([]string{os.Args[0]}, args...)

	// Parse command-line flags for subcommands
	flags, err := cli.ParseFlags(cliArgs)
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

	// Create parser - use simple parser for better compatibility with active/incomplete binlog files
	// The simple parser doesn't rely on go-mysql's strict validation
	p := parser.NewSimpleParser(*faultTolerant)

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
	c.RegisterCommand(cli.NewServeCommand(cfg))
	c.RegisterCommand(cli.NewVersionCommand(os.Stdout))

	// Run CLI with the filtered args
	if err := c.Run(context.Background(), cliArgs); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// printMainHelp prints the main help message
func printMainHelp() {
	fmt.Fprintf(os.Stdout, "GoBinlog - MySQL Binlog Analysis Tool\n\n")
	fmt.Fprintf(os.Stdout, "Usage:\n")
	fmt.Fprintf(os.Stdout, "  gobinlog <command> [flags]\n\n")
	fmt.Fprintf(os.Stdout, "Available Commands:\n")
	fmt.Fprintf(os.Stdout, "  analyze    Analyze binlog file(s)\n")
	fmt.Fprintf(os.Stdout, "  serve      Start web dashboard\n")
	fmt.Fprintf(os.Stdout, "  version    Show version information\n\n")
	fmt.Fprintf(os.Stdout, "Global Flags:\n")
	fmt.Fprintf(os.Stdout, "  -fault-tolerant   Enable fault-tolerant parsing for active/incomplete binlog files\n")
	fmt.Fprintf(os.Stdout, "  -h, -help         Show this help message\n\n")
	fmt.Fprintf(os.Stdout, "Use \"gobinlog <command> -h\" for more information about a command.\n\n")
	fmt.Fprintf(os.Stdout, "Examples:\n")
	fmt.Fprintf(os.Stdout, "  # Analyze a single binlog file\n")
	fmt.Fprintf(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161\n\n")
	fmt.Fprintf(os.Stdout, "  # Output as JSON\n")
	fmt.Fprintf(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161 --output-format json\n\n")
	fmt.Fprintf(os.Stdout, "  # Batch analyze all binlogs in directory\n")
	fmt.Fprintf(os.Stdout, "  gobinlog analyze -d /data/mysql/5.7 --recursive\n\n")
	fmt.Fprintf(os.Stdout, "  # Start web dashboard\n")
	fmt.Fprintf(os.Stdout, "  gobinlog serve\n\n")
}
