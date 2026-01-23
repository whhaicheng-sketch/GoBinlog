// Package cli provides command-line interface functionality.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/whhaicheng-sketch/GoBinlog/internal/analyzer"
	"github.com/whhaicheng-sketch/GoBinlog/internal/config"
	"github.com/whhaicheng-sketch/GoBinlog/internal/converter"
	"github.com/whhaicheng-sketch/GoBinlog/internal/parser"
	"github.com/whhaicheng-sketch/GoBinlog/internal/web"
)

// ParseFlags parses command-line flags from args.
func ParseFlags(args []string) (*config.Flags, error) {
	flags := &config.Flags{}

	// Skip program name
	if len(args) > 0 {
		args = args[1:]
	}

	// Parse flags
	for i := 0; i < len(args); i++ {
		arg := args[i]

		switch {
		case arg == "-f" || arg == "--file":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--file requires a path argument")
			}
			flags.File = args[i+1]
			i++

		case arg == "-d" || arg == "--directory":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--directory requires a path argument")
			}
			flags.Directory = args[i+1]
			i++

		case arg == "-r" || arg == "--recursive":
			flags.Recursive = true

		case arg == "--long-transaction-threshold":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--long-transaction-threshold requires a duration argument")
			}
			duration, err := time.ParseDuration(args[i+1])
			if err != nil {
				return nil, fmt.Errorf("invalid duration: %w", err)
			}
			flags.LongTransactionThreshold = &duration
			i++

		case arg == "--large-transaction-rows":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--large-transaction-rows requires a number argument")
			}
			var rows uint64
			_, err := fmt.Sscanf(args[i+1], "%d", &rows)
			if err != nil {
				return nil, fmt.Errorf("invalid row count: %w", err)
			}
			flags.LargeTransactionRows = &rows
			i++

		case arg == "--large-transaction-size":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--large-transaction-size requires a size argument")
			}
			size, err := parseBytes(args[i+1])
			if err != nil {
				return nil, fmt.Errorf("invalid size: %w", err)
			}
			flags.LargeTransactionSize = &size
			i++

		case arg == "--output-format":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--output-format requires a format argument")
			}
			flags.OutputFormat = args[i+1]
			i++

		case arg == "-o" || arg == "--output":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--output requires a path argument")
			}
			flags.OutputPath = args[i+1]
			i++

		case arg == "-c" || arg == "--config":
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--config requires a path argument")
			}
			flags.ConfigPath = args[i+1]
			i++

		default:
			// Unknown flag, skip (could be subcommand)
			// Continue to allow subcommand parsing
		}
	}

	return flags, nil
}

// parseBytes parses a size string (e.g., "10MB", "1GB") to bytes.
func parseBytes(s string) (uint64, error) {
	// Simple implementation for common formats
	var size uint64
	var multiplier uint64 = 1

	if strings.HasSuffix(strings.ToUpper(s), "B") {
		s = strings.TrimSuffix(strings.ToUpper(s), "B")
	}

	if strings.HasSuffix(s, "K") {
		multiplier = 1024
		s = strings.TrimSuffix(s, "K")
	} else if strings.HasSuffix(s, "M") {
		multiplier = 1024 * 1024
		s = strings.TrimSuffix(s, "M")
	} else if strings.HasSuffix(s, "G") {
		multiplier = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "G")
	}

	_, err := fmt.Sscanf(s, "%d", &size)
	if err != nil {
		return 0, err
	}

	return size * multiplier, nil
}

// Command defines a CLI command.
type Command interface {
	// Run executes the command with the given arguments.
	Run(ctx context.Context, args []string) error

	// Name returns the command name.
	Name() string

	// Description returns a brief description of the command.
	Description() string
}

// CLI is the command-line interface.
type CLI struct {
	config     *config.Config
	stdout     io.Writer
	stderr     io.Writer
	commands   map[string]Command
}

// NewCLI creates a new CLI instance.
func NewCLI(cfg *config.Config, stdout, stderr io.Writer) *CLI {
	return &CLI{
		config:   cfg,
		stdout:   stdout,
		stderr:   stderr,
		commands: make(map[string]Command),
	}
}

// RegisterCommand registers a command.
func (c *CLI) RegisterCommand(cmd Command) {
	c.commands[cmd.Name()] = cmd
}

// Run executes the CLI with the given arguments.
func (c *CLI) Run(ctx context.Context, args []string) error {
	if len(args) < 2 {
		// No command specified, show help
		return c.showHelp()
	}

	// Look for the command
	cmdName := args[1]
	cmd, ok := c.commands[cmdName]
	if !ok {
		return fmt.Errorf("unknown command: %s", cmdName)
	}

	// Run the command
	return cmd.Run(ctx, args[2:])
}

func (c *CLI) showHelp() error {
	fmt.Fprintf(c.stdout, "GoBinlog - MySQL Binlog Analysis Tool\n\n")
	fmt.Fprintf(c.stdout, "Usage:\n")
	fmt.Fprintf(c.stdout, "  gobinlog <command> [flags]\n\n")
	fmt.Fprintf(c.stdout, "Available Commands:\n")
	for name, cmd := range c.commands {
		desc := cmd.Description()
		if desc == "" {
			desc = "No description available"
		}
		fmt.Fprintf(c.stdout, "  %-12s %s\n", name, desc)
	}
	fmt.Fprintf(c.stdout, "\nGlobal Flags:\n")
	fmt.Fprintf(c.stdout, "  -fault-tolerant             Enable fault-tolerant parsing for active/incomplete binlog files\n")
	fmt.Fprintf(c.stdout, "\nUse \"gobinlog <command> -h\" for more information about a command.\n")
	return nil
}

// showAnalyzeHelp shows detailed help for the analyze command
func showAnalyzeHelp() error {
	fmt.Fprintln(os.Stdout, "gobinlog analyze - Analyze binlog file(s)")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Usage:")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze [flags]")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "File Selection (one required):")
	fmt.Fprintln(os.Stdout, "  -f, --file <path>           Binlog file to analyze")
	fmt.Fprintln(os.Stdout, "  -d, --directory <dir>       Analyze all binlogs in directory")
	fmt.Fprintln(os.Stdout, "  -r, --recursive             Scan directories recursively")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Threshold Configuration:")
	fmt.Fprintln(os.Stdout, "  --long-transaction-threshold <duration>")
	fmt.Fprintln(os.Stdout, "                              Long transaction threshold (default: 60s)")
	fmt.Fprintln(os.Stdout, "  --large-transaction-rows <uint>")
	fmt.Fprintln(os.Stdout, "                              Large transaction row threshold (default: 10000)")
	fmt.Fprintln(os.Stdout, "  --large-transaction-size <size>")
	fmt.Fprintln(os.Stdout, "                              Large transaction size threshold (default: 10MB)")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Output Options:")
	fmt.Fprintln(os.Stdout, "  --output-format <format>   Output format: text, json, markdown (default: text)")
	fmt.Fprintln(os.Stdout, "  -o, --output <path>        Write output to file")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Examples:")
	fmt.Fprintln(os.Stdout, "  # Analyze a single binlog file")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Output as JSON")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161 --output-format json")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Output as Markdown")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161 --output-format markdown")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Batch analyze all binlogs in directory")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze -d /data/mysql/5.7 --recursive")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Save output to file")
	fmt.Fprintln(os.Stdout, "  gobinlog analyze -f /data/mysql/5.7/binlog.000161 -o report.txt")
	fmt.Fprintln(os.Stdout)
	return nil
}

// ConverterFactory is a function that creates a converter for a given format.
type ConverterFactory func(format converter.Format) (converter.Converter, error)

// NewAnalyzeCommand creates the analyze command.
func NewAnalyzeCommand(cfg *config.Config, parserImpl parser.Parser, analyzerImpl analyzer.Analyzer, convFactory ConverterFactory) Command {
	return &analyzeCommand{
		cfg:            cfg,
		parser:         parserImpl,
		analyzer:       analyzerImpl,
		converterFactory: convFactory,
		stdout:         os.Stdout,
		stderr:         os.Stderr,
	}
}

// analyzeCommand implements the analyze command.
type analyzeCommand struct {
	cfg              *config.Config
	parser           parser.Parser
	analyzer         analyzer.Analyzer
	converterFactory ConverterFactory
	stdout           io.Writer
	stderr           io.Writer
}

func (c *analyzeCommand) Run(ctx context.Context, args []string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// Check for help flag
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return showAnalyzeHelp()
		}
	}

	// Parse flags for this command
	flags, err := ParseFlags(append([]string{"gobinlog", "analyze"}, args...))
	if err != nil {
		return fmt.Errorf("failed to parse flags: %w", err)
	}

	// Merge flags with config
	cfg := c.cfg.MergeFlags(flags)

	// Determine input source
	var inputPath string
	if flags.File != "" {
		inputPath = flags.File
	} else if flags.Directory != "" {
		inputPath = flags.Directory
	} else {
		return fmt.Errorf("no input file specified; use -f/--file to specify a binlog file or -d/--directory for batch processing")
	}

	// Check if input is a file or directory
	info, err := os.Stat(inputPath)
	if err != nil {
		return fmt.Errorf("failed to stat input path: %w", err)
	}

	if info.IsDir() {
		// Batch processing mode
		return c.runBatchAnalysis(ctx, cfg, flags, inputPath)
	}

	// Single file analysis mode
	return c.analyzeSingleFile(ctx, cfg, flags, inputPath)
}

// runBatchAnalysis performs batch analysis on a directory of binlog files.
func (c *analyzeCommand) runBatchAnalysis(ctx context.Context, cfg *config.Config, flags *config.Flags, dirPath string) error {
	// Find all binlog files
	binlogFiles, err := c.findBinlogFiles(dirPath, flags.Recursive)
	if err != nil {
		return fmt.Errorf("failed to find binlog files: %w", err)
	}

	if len(binlogFiles) == 0 {
		return fmt.Errorf("no binlog files found in %s", dirPath)
	}

	fmt.Fprintf(c.stderr, "Found %d binlog file(s) to analyze\n", len(binlogFiles))

	// Analyze each file
	var results []*analyzer.AnalysisResult
	var totalWarnings int

	for i, filePath := range binlogFiles {
		fmt.Fprintf(c.stderr, "\n[%d/%d] Analyzing: %s\n", i+1, len(binlogFiles), filePath)

		result, warnings, err := c.analyzeFile(ctx, cfg, filePath)
		if err != nil {
			fmt.Fprintf(c.stderr, "  Error: %v\n", err)
			continue
		}

		results = append(results, result)
		totalWarnings += warnings

		fmt.Fprintf(c.stderr, "  OK: %d events, %d long transactions, %d large transactions\n",
			result.File.EventCount,
			len(result.Transactions.LongTransactions),
			len(result.Transactions.LargeTransactions))
	}

	// Generate batch report
	return c.outputBatchReport(cfg, flags, results, totalWarnings)
}

// analyzeSingleFile analyzes a single binlog file.
func (c *analyzeCommand) analyzeSingleFile(ctx context.Context, cfg *config.Config, flags *config.Flags, filePath string) error {
	result, _, err := c.analyzeFile(ctx, cfg, filePath)
	if err != nil {
		return err
	}

	// Determine output format
	outputFormat := converter.FormatText
	if flags.OutputFormat != "" {
		outputFormat = converter.Format(flags.OutputFormat)
	} else if cfg.Output.Format != "" {
		outputFormat = converter.Format(cfg.Output.Format)
	}

	// Create converter using factory
	conv, err := c.converterFactory(outputFormat)
	if err != nil {
		return fmt.Errorf("failed to create converter: %w", err)
	}

	// Convert result
	output, err := conv.Convert(result)
	if err != nil {
		return fmt.Errorf("failed to convert output: %w", err)
	}

	// Write output
	if flags.OutputPath != "" {
		err = os.WriteFile(flags.OutputPath, output, 0644)
		if err != nil {
			return fmt.Errorf("failed to write output file: %w", err)
		}
		fmt.Fprintf(c.stderr, "Output written to: %s\n", flags.OutputPath)
	} else {
		if _, err := c.stdout.Write(output); err != nil {
			return fmt.Errorf("failed to write output: %w", err)
		}
	}

	// Check for warnings
	hasWarnings := len(result.Transactions.LongTransactions) > 0 ||
		len(result.Transactions.LargeTransactions) > 0
	if hasWarnings {
		fmt.Fprintf(c.stderr, "\nWarning: Issues found in binlog\n")
	}

	return nil
}

// analyzeFile analyzes a single binlog file and returns the result.
func (c *analyzeCommand) analyzeFile(ctx context.Context, cfg *config.Config, filePath string) (*analyzer.AnalysisResult, int, error) {
	// Get file info for size
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get file info: %w", err)
	}

	// Parse events using ParseFile (supports fault-tolerant parsing)
	events, err := c.parser.ParseFile(ctx, filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to parse binlog: %w", err)
	}

	// Parse transactions using ParseFileTransactions (supports fault-tolerant parsing)
	transactions, err := c.parser.ParseFileTransactions(ctx, filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to parse transactions: %w", err)
	}

	// Configure analyzer
	analyzerCfg := analyzer.Config{
		LongTransactionThreshold: cfg.Thresholds.LongTransaction,
		LargeTransactionRows:     cfg.Thresholds.LargeTransactionRows,
		LargeTransactionSize:     cfg.Thresholds.LargeTransactionSize,
		SpeedWindowSize:          cfg.Speed.WindowSize,
		SpeedPeakThreshold:       cfg.Speed.PeakThreshold,
	}
	implAnalyzer := analyzer.NewAnalyzer(analyzerCfg)

	// Analyze
	result, err := implAnalyzer.Analyze(ctx, events, transactions)
	if err != nil {
		return nil, 0, fmt.Errorf("analysis failed: %w", err)
	}

	// Set file info
	result.File.Path = filePath
	result.File.Size = uint64(fileInfo.Size())
	result.File.ServerVersion = c.parser.GetServerVersion()

	// Count warnings
	warningCount := len(result.Transactions.LongTransactions) + len(result.Transactions.LargeTransactions)

	return result, warningCount, nil
}

// findBinlogFiles finds all binlog files in the given directory.
func (c *analyzeCommand) findBinlogFiles(dirPath string, recursive bool) ([]string, error) {
	var files []string

	err := filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories if not recursive
		if info.IsDir() {
			if path != dirPath && !recursive {
				return filepath.SkipDir
			}
			return nil
		}

		// Check if file looks like a binlog file
		// Common patterns: mysql-bin.XXXXXX, binlog.XXXXXX, .000001, etc.
		fileName := filepath.Base(path)
		isBinlog := strings.Contains(fileName, "binlog") ||
			strings.Contains(fileName, ".00000") ||
			strings.HasSuffix(fileName, ".binlog")

		if isBinlog {
			files = append(files, path)
		}

		return nil
	})

	return files, err
}

// outputBatchReport generates and outputs a batch analysis report.
func (c *analyzeCommand) outputBatchReport(cfg *config.Config, flags *config.Flags, results []*analyzer.AnalysisResult, totalWarnings int) error {
	// Create batch summary
	batchResult := &analyzer.AnalysisResult{
		File: analyzer.FileInfo{
			Path:       "Batch Analysis",
			EventCount: 0,
		},
		Transactions: analyzer.TransactionAnalysis{},
		Tables:       []analyzer.TableStatistic{},
		Speed:        analyzer.SpeedAnalysis{},
		Summary:      analyzer.Summary{},
	}

	// Aggregate statistics
	for _, result := range results {
		batchResult.File.EventCount += result.File.EventCount
		batchResult.File.Size += result.File.Size
		batchResult.Transactions.LongTransactions = append(
			batchResult.Transactions.LongTransactions,
			result.Transactions.LongTransactions...)
		batchResult.Transactions.LargeTransactions = append(
			batchResult.Transactions.LargeTransactions,
			result.Transactions.LargeTransactions...)
		batchResult.Tables = append(batchResult.Tables, result.Tables...)
	}

	// Sort and limit results
	sort.Slice(batchResult.Transactions.LongTransactions, func(i, j int) bool {
		return batchResult.Transactions.LongTransactions[i].Duration > batchResult.Transactions.LongTransactions[j].Duration
	})

	sort.Slice(batchResult.Transactions.LargeTransactions, func(i, j int) bool {
		return batchResult.Transactions.LargeTransactions[i].Size > batchResult.Transactions.LargeTransactions[j].Size
	})

	sort.Slice(batchResult.Tables, func(i, j int) bool {
		return batchResult.Tables[i].TotalSize > batchResult.Tables[j].TotalSize
	})

	// Limit results to top 100 each
	if len(batchResult.Transactions.LongTransactions) > 100 {
		batchResult.Transactions.LongTransactions = batchResult.Transactions.LongTransactions[:100]
	}
	if len(batchResult.Transactions.LargeTransactions) > 100 {
		batchResult.Transactions.LargeTransactions = batchResult.Transactions.LargeTransactions[:100]
	}
	if len(batchResult.Tables) > 100 {
		batchResult.Tables = batchResult.Tables[:100]
	}

	// Determine output format
	outputFormat := converter.FormatText
	if flags.OutputFormat != "" {
		outputFormat = converter.Format(flags.OutputFormat)
	} else if cfg.Output.Format != "" {
		outputFormat = converter.Format(cfg.Output.Format)
	}

	// Create converter
	conv, err := c.converterFactory(outputFormat)
	if err != nil {
		return fmt.Errorf("failed to create converter: %w", err)
	}

	// Convert result
	output, err := conv.Convert(batchResult)
	if err != nil {
		return fmt.Errorf("failed to convert output: %w", err)
	}

	// Write output
	if flags.OutputPath != "" {
		err = os.WriteFile(flags.OutputPath, output, 0644)
		if err != nil {
			return fmt.Errorf("failed to write output file: %w", err)
		}
		fmt.Fprintf(c.stderr, "Output written to: %s\n", flags.OutputPath)
	} else {
		if _, err := c.stdout.Write(output); err != nil {
			return fmt.Errorf("failed to write output: %w", err)
		}
	}

	// Report warnings
	if totalWarnings > 0 {
		fmt.Fprintf(c.stderr, "\nWarning: Found %d total issues across %d file(s)\n", totalWarnings, len(results))
	}

	return nil
}

func (c *analyzeCommand) Name() string {
	return "analyze"
}

func (c *analyzeCommand) Description() string {
	return "Analyze binlog file(s)"
}

// NewServeCommand creates the serve command.
func NewServeCommand(cfg *config.Config) Command {
	return &serveCommand{
		cfg:    cfg,
		stdout: os.Stdout,
		stderr: os.Stderr,
	}
}

// serveCommand implements the serve command.
type serveCommand struct {
	cfg    *config.Config
	stdout io.Writer
	stderr io.Writer
}

func (c *serveCommand) Run(ctx context.Context, args []string) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// Check for help flag
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return showServeHelp()
		}
	}

	// Create web server
	srv := web.NewServer(c.cfg)

	// Start server
	fmt.Fprintf(c.stderr, "Starting GoBinlog web server on %s:%d\n",
		c.cfg.Web.Host, c.cfg.Web.Port)

	return srv.ListenAndServe(ctx)
}

func (c *serveCommand) Name() string {
	return "serve"
}

func (c *serveCommand) Description() string {
	return "Start web dashboard"
}

// showServeHelp shows detailed help for the serve command
func showServeHelp() error {
	fmt.Fprintln(os.Stdout, "gobinlog serve - Start web dashboard")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Usage:")
	fmt.Fprintln(os.Stdout, "  gobinlog serve")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Description:")
	fmt.Fprintln(os.Stdout, "  Starts the GoBinlog web server for binlog analysis through a web interface.")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "The web server provides:")
	fmt.Fprintln(os.Stdout, "  - File upload interface for binlog analysis")
	fmt.Fprintln(os.Stdout, "  - Real-time analysis results display")
	fmt.Fprintln(os.Stdout, "  - Download reports in multiple formats")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Server Configuration:")
	fmt.Fprintln(os.Stdout, "  The server listens on 0.0.0.0:9000 by default.")
	fmt.Fprintln(os.Stdout, "  Configuration can be changed via config file (~/.gobinlog.yaml).")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "API Endpoints:")
	fmt.Fprintln(os.Stdout, "  GET  /health           Health check")
	fmt.Fprintln(os.Stdout, "  POST /upload           Upload binlog file for analysis")
	fmt.Fprintln(os.Stdout, "  GET  /jobs/{id}        Get analysis results by job ID")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "Examples:")
	fmt.Fprintln(os.Stdout, "  # Start the web server")
	fmt.Fprintln(os.Stdout, "  gobinlog serve")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Check server health")
	fmt.Fprintln(os.Stdout, "  curl http://localhost:9000/health")
	fmt.Fprintln(os.Stdout)
	fmt.Fprintln(os.Stdout, "  # Upload a binlog file")
	fmt.Fprintln(os.Stdout, "  curl -F \"file=@/data/mysql/5.7/binlog.000161\" http://localhost:9000/upload")
	fmt.Fprintln(os.Stdout)
	return nil
}

// NewVersionCommand creates the version command.
func NewVersionCommand(stdout io.Writer) Command {
	return &versionCommand{stdout: stdout}
}

// versionCommand implements the version command.
type versionCommand struct {
	stdout io.Writer
}

func (c *versionCommand) Run(ctx context.Context, args []string) error {
	if c.stdout == nil {
		c.stdout = os.Stdout
	}
	fmt.Fprintf(c.stdout, "GoBinlog version 0.1.0\n")
	fmt.Fprintf(c.stdout, "Built with Go %s\n", runtime.Version())
	return nil
}

func (c *versionCommand) Name() string {
	return "version"
}

func (c *versionCommand) Description() string {
	return "Show version information"
}
