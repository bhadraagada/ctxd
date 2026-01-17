// ctxd is the universal memory daemon for AI CLI tools.
package main

import (
	"bufio"
	"fmt"
	"os"

	"github.com/opencode-ai/ctxd/adapters/opencode"
	"github.com/opencode-ai/ctxd/internal/config"
	"github.com/opencode-ai/ctxd/internal/daemon"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// Check for MCP mode
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		return runMCP()
	}

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Check if already running
	if daemon.IsRunning() {
		return fmt.Errorf("ctxd is already running")
	}

	// Create and run daemon
	d, err := daemon.New(cfg)
	if err != nil {
		return err
	}

	return d.Run()
}

// runMCP runs ctxd in MCP (Model Context Protocol) server mode.
// This mode reads JSON-RPC requests from stdin and writes responses to stdout.
func runMCP() error {
	adapter := opencode.New()
	scanner := bufio.NewScanner(os.Stdin)

	// Increase buffer size for large requests
	const maxScanTokenSize = 1024 * 1024 // 1MB
	buf := make([]byte, maxScanTokenSize)
	scanner.Buffer(buf, maxScanTokenSize)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		resp, err := adapter.HandleMCPRequest(line)
		if err != nil {
			fmt.Fprintf(os.Stderr, "MCP error: %v\n", err)
			continue
		}

		if resp != nil {
			fmt.Println(string(resp))
		}
	}

	return scanner.Err()
}
