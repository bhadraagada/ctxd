// ctx is the CLI for managing ctxd memory.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/opencode-ai/ctxd/internal/color"
	"github.com/opencode-ai/ctxd/internal/config"
	"github.com/opencode-ai/ctxd/internal/daemon"
	"github.com/opencode-ai/ctxd/internal/git"
	"github.com/opencode-ai/ctxd/internal/memory"
	"github.com/opencode-ai/ctxd/internal/proxy"
)

const version = "0.1.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		color.Errorf("%v", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return printHelp()
	}

	cmd := args[0]
	cmdArgs := args[1:]

	switch cmd {
	case "help", "--help", "-h":
		return printHelp()
	case "version", "--version", "-v":
		fmt.Printf("ctx version %s\n", version)
		return nil

	// Daemon management
	case "start":
		return cmdStart(cmdArgs)
	case "stop":
		return cmdStop(cmdArgs)
	case "status":
		return cmdStatus(cmdArgs)
	case "logs":
		return cmdLogs(cmdArgs)

	// Memory operations
	case "get":
		return cmdGet(cmdArgs)
	case "set":
		return cmdSet(cmdArgs)
	case "ls", "list":
		return cmdList(cmdArgs)
	case "rm", "delete":
		return cmdDelete(cmdArgs)
	case "search":
		return cmdSearch(cmdArgs)
	case "semantic", "sem":
		return cmdSemanticSearch(cmdArgs)
	case "edit":
		return cmdEdit(cmdArgs)

	// Context
	case "context":
		return cmdContext(cmdArgs)

	// Suggestions
	case "pending":
		return cmdPending(cmdArgs)
	case "approve":
		return cmdApprove(cmdArgs)
	case "reject":
		return cmdReject(cmdArgs)

	// Init and diagnostics
	case "init":
		return cmdInit(cmdArgs)
	case "doctor":
		return cmdDoctor(cmdArgs)

	// Adapter/wrapper
	case "wrap":
		return cmdWrap(cmdArgs)

	// Tool-specific commands
	case "adapters":
		return cmdAdapters(cmdArgs)
	case "cursor":
		return cmdCursor(cmdArgs)
	case "aider":
		return cmdAider(cmdArgs)
	case "cline":
		return cmdCline(cmdArgs)
	case "claude":
		return cmdClaude(cmdArgs)

	// Import/Export
	case "export":
		return cmdExport(cmdArgs)
	case "import":
		return cmdImport(cmdArgs)

	// Session commands
	case "session":
		return cmdSession(cmdArgs)

	// Proxy command
	case "proxy":
		return cmdProxy(cmdArgs)

	// Hook command - for AI CLI tool integration
	case "hook":
		return cmdHook(cmdArgs)

	default:
		return fmt.Errorf("unknown command: %s\nRun 'ctx help' for usage", cmd)
	}
}

func printHelp() error {
	help := `ctx - Universal memory CLI for AI coding tools

Usage: ctx <command> [arguments]

Daemon Commands:
  start         Start the ctxd daemon
  stop          Stop the ctxd daemon  
  status        Check daemon status
  logs          View daemon logs

Memory Commands:
  get <id>      Get a memory entry by ID
  set           Create or update a memory entry
  ls            List memory entries
  rm <id>       Delete a memory entry
  search <q>    Search memories (keyword match)
  semantic <q>  Search memories (semantic/AI similarity)
  edit          Edit memories in $EDITOR

Context Commands:
  context       Get merged context for current repo/tool

Suggestion Commands:
  pending       List pending suggestions
  approve <id>  Approve a suggestion
  reject <id>   Reject a suggestion

Adapter Commands:
  adapters      List available adapters
  wrap <tool>   Run a tool with context injection
  cursor        Cursor IDE integration
  aider         Aider integration
  cline         Cline extension integration
  claude        Claude Code integration

Import/Export Commands:
  export        Export memories to JSON or Markdown
  import        Import memories from JSON file

Other Commands:
  init          Initialize memory for current repo
  doctor        Diagnose ctxd setup
  version       Print version
  help          Show this help

Session Commands:
  session list     List recent sessions
  session context  Get merged session context
  session push     Push a session update (for testing)
  session get      Get a specific session

Proxy Commands:
  proxy start      Start LLM API proxy (captures context automatically)
  proxy stop       Stop the proxy
  proxy status     Check proxy status
  proxy captured   List captured contexts

Hook Commands:
  hook context     Output context for hook consumption (stdout)
  hook setup       Setup hooks for an AI CLI tool
  hook capture     Capture context from hook event
  hook test        Test hook integration

Examples:
  ctx start                        # Start the daemon
  ctx set --scope user --type preference "Always use TypeScript"
  ctx ls --scope user              # List user memories
  ctx context --tool opencode      # Get context for opencode
  ctx wrap opencode "fix the bug"  # Run opencode with context
  ctx cursor inject                # Inject context into .cursorrules
  ctx aider inject                 # Inject context into .aider.model.md
  ctx export -o backup.json        # Export all memories
  ctx import backup.json           # Import from backup

For more information, visit: https://github.com/opencode-ai/ctxd
`
	fmt.Print(help)
	return nil
}

// Daemon commands

func cmdStart(args []string) error {
	if daemon.IsRunning() {
		color.Infof("ctxd is already running")
		return nil
	}

	// Start daemon in background
	exe, err := os.Executable()
	if err != nil {
		return err
	}

	// Get the ctxd binary path (should be alongside ctx)
	ctxdPath := strings.TrimSuffix(exe, "ctx") + "ctxd"
	if runtime.GOOS == "windows" {
		ctxdPath = strings.TrimSuffix(exe, "ctx.exe") + "ctxd.exe"
	}

	// Check if ctxd exists, otherwise try current directory
	if _, err := os.Stat(ctxdPath); os.IsNotExist(err) {
		ctxdPath = "ctxd"
	}

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// On Windows, use PowerShell Start-Process to detach properly
		cmd = exec.Command("powershell", "-Command",
			fmt.Sprintf("Start-Process -FilePath '%s' -WindowStyle Hidden", ctxdPath))
	} else {
		cmd = exec.Command(ctxdPath)
		cmd.Stdout = nil
		cmd.Stderr = nil
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start daemon: %w", err)
	}

	// Wait for PowerShell to finish launching the process
	if runtime.GOOS == "windows" {
		cmd.Wait()
	}

	// Wait a moment for daemon startup
	time.Sleep(1 * time.Second)

	if daemon.IsRunning() {
		cfg, _ := config.Load()
		color.Successf("ctxd started on %s", cfg.Address())
	} else {
		color.Warningf("ctxd started (check logs if issues)")
	}

	return nil
}

func cmdStop(args []string) error {
	if !daemon.IsRunning() {
		color.Infof("ctxd is not running")
		return nil
	}

	// First try PID file approach
	pid, err := daemon.ReadPid()
	if err == nil {
		process, err := os.FindProcess(pid)
		if err == nil {
			if err := process.Kill(); err == nil {
				os.Remove(config.PidPath())
				color.Successf("ctxd stopped")
				return nil
			}
		}
	}

	// Fallback: find process by port on Windows
	if runtime.GOOS == "windows" {
		cfg, _ := config.Load()
		port := fmt.Sprintf("%d", cfg.Server.Port)
		// Use netstat to find the PID
		cmd := exec.Command("cmd", "/C", "netstat -ano | findstr :"+port)
		output, err := cmd.Output()
		if err == nil {
			lines := strings.Split(string(output), "\n")
			for _, line := range lines {
				if strings.Contains(line, "LISTENING") {
					fields := strings.Fields(line)
					if len(fields) >= 5 {
						if p, err := strconv.Atoi(fields[len(fields)-1]); err == nil {
							process, err := os.FindProcess(p)
							if err == nil {
								process.Kill()
								color.Successf("ctxd stopped")
								return nil
							}
						}
					}
				}
			}
		}
	}

	return fmt.Errorf("could not stop daemon - try killing the process manually")
}

func cmdStatus(args []string) error {
	if !daemon.IsRunning() {
		color.Warningf("ctxd is not running")
		return nil
	}

	cfg, _ := config.Load()
	resp, err := http.Get(cfg.BaseURL() + "/health")
	if err != nil {
		color.Warningf("ctxd is running but not responding")
		return nil
	}
	defer resp.Body.Close()

	var health map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&health)

	color.Successf("ctxd is running on %s", cfg.Address())
	if stats, ok := health["stats"].(map[string]interface{}); ok {
		fmt.Printf("  Memories: %s\n", color.Highlight(fmt.Sprintf("%.0f", stats["memories"])))
		fmt.Printf("  Pending suggestions: %s\n", color.Highlight(fmt.Sprintf("%.0f", stats["pending_suggestions"])))
	}
	return nil
}

func cmdLogs(args []string) error {
	logPath := config.LogPath()
	if _, err := os.Stat(logPath); os.IsNotExist(err) {
		color.Infof("No logs found")
		return nil
	}

	// Show last 50 lines
	cmd := exec.Command("tail", "-50", logPath)
	if runtime.GOOS == "windows" {
		// Windows: use PowerShell
		cmd = exec.Command("powershell", "-Command", fmt.Sprintf("Get-Content '%s' -Tail 50", logPath))
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// Memory commands

func cmdGet(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx get <id>")
	}

	resp, err := apiGet("/v1/memory/" + args[0])
	if err != nil {
		return err
	}

	var m memory.Memory
	if err := json.Unmarshal(resp, &m); err != nil {
		return err
	}

	fmt.Printf("%s %s\n", color.Muted("ID:"), color.FormatID(m.ID))
	fmt.Printf("%s %s\n", color.Muted("Scope:"), color.FormatScope(m.Scope))
	fmt.Printf("%s %s\n", color.Muted("Type:"), color.FormatType(string(m.Type)))
	fmt.Printf("%s %.2f\n", color.Muted("Confidence:"), m.Confidence)
	fmt.Printf("%s %s\n", color.Muted("Source:"), m.Source)
	fmt.Printf("%s %s\n", color.Muted("Created:"), m.CreatedAt.Format(time.RFC3339))
	fmt.Printf("%s %s\n", color.Muted("Updated:"), m.UpdatedAt.Format(time.RFC3339))
	if len(m.Tags) > 0 {
		fmt.Printf("%s %s\n", color.Muted("Tags:"), strings.Join(m.Tags, ", "))
	}
	fmt.Printf("\n%s\n", m.Content)

	return nil
}

func cmdSet(args []string) error {
	// Parse flags
	scope := "user:*"
	memType := "preference"
	source := "ctx-cli"
	var tags []string

	i := 0
	for i < len(args) {
		switch args[i] {
		case "--scope", "-s":
			if i+1 < len(args) {
				scope = args[i+1]
				i += 2
				continue
			}
		case "--type", "-t":
			if i+1 < len(args) {
				memType = args[i+1]
				i += 2
				continue
			}
		case "--tags":
			if i+1 < len(args) {
				tags = strings.Split(args[i+1], ",")
				i += 2
				continue
			}
		case "--source":
			if i+1 < len(args) {
				source = args[i+1]
				i += 2
				continue
			}
		}
		break
	}

	content := strings.Join(args[i:], " ")
	if content == "" {
		return fmt.Errorf("usage: ctx set [--scope <scope>] [--type <type>] <content>")
	}

	m := memory.Memory{
		Scope:      scope,
		Type:       memory.Type(memType),
		Content:    content,
		Tags:       tags,
		Source:     source,
		Confidence: 1.0,
	}

	resp, err := apiPost("/v1/memory", m)
	if err != nil {
		return err
	}

	var created memory.Memory
	json.Unmarshal(resp, &created)

	color.Successf("Created memory: %s", color.FormatID(created.ID))
	return nil
}

func cmdList(args []string) error {
	// Parse flags
	params := []string{}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--scope", "-s":
			if i+1 < len(args) {
				params = append(params, "scope="+args[i+1])
				i++
			}
		case "--type", "-t":
			if i+1 < len(args) {
				params = append(params, "type="+args[i+1])
				i++
			}
		case "--limit", "-n":
			if i+1 < len(args) {
				params = append(params, "limit="+args[i+1])
				i++
			}
		}
	}

	url := "/v1/memory"
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	resp, err := apiGet(url)
	if err != nil {
		return err
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return err
	}

	if result.Count == 0 {
		color.Infof("No memories found")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, color.TableHeader("ID", "SCOPE", "TYPE", "CONTENT", "UPDATED"))
	for _, m := range result.Memories {
		content := m.Content
		if len(content) > 50 {
			content = content[:47] + "..."
		}
		content = strings.ReplaceAll(content, "\n", " ")
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			color.FormatID(m.ID),
			color.FormatScope(m.Scope),
			color.FormatType(string(m.Type)),
			content,
			color.Muted(m.UpdatedAt.Format("2006-01-02")),
		)
	}
	w.Flush()

	fmt.Printf("\nTotal: %s memories\n", color.Highlight(strconv.Itoa(result.Count)))
	return nil
}

func cmdDelete(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx rm <id>")
	}

	if err := apiDelete("/v1/memory/" + args[0]); err != nil {
		return err
	}

	color.Successf("Memory deleted")
	return nil
}

func cmdSearch(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx search <query>")
	}

	query := strings.Join(args, " ")
	resp, err := apiGet("/v1/memory/search?q=" + query)
	if err != nil {
		return err
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
	}
	json.Unmarshal(resp, &result)

	if result.Count == 0 {
		color.Infof("No memories found")
		return nil
	}

	for _, m := range result.Memories {
		fmt.Printf("[%s] %s (%s)\n", color.FormatID(m.ID), color.FormatType(string(m.Type)), color.FormatScope(m.Scope))
		fmt.Printf("  %s\n\n", m.Content)
	}

	return nil
}

func cmdSemanticSearch(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx semantic <query> [--limit N]")
	}

	limit := 10
	queryParts := []string{}

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--limit", "-n":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = n
				}
				i++
			}
		default:
			queryParts = append(queryParts, args[i])
		}
	}

	query := strings.Join(queryParts, " ")
	if query == "" {
		return fmt.Errorf("query is required")
	}

	resp, err := apiGet(fmt.Sprintf("/v1/memory/semantic?q=%s&limit=%d", query, limit))
	if err != nil {
		return err
	}

	var result struct {
		Memories []struct {
			memory.Memory
			Similarity float64 `json:"similarity"`
		} `json:"memories"`
		Count    int  `json:"count"`
		Semantic bool `json:"semantic"`
	}
	json.Unmarshal(resp, &result)

	if result.Count == 0 {
		color.Infof("No semantically similar memories found")
		return nil
	}

	fmt.Printf("Found %s semantically similar memories:\n\n", color.Highlight(strconv.Itoa(result.Count)))
	for _, m := range result.Memories {
		similarity := fmt.Sprintf("%.1f%%", m.Similarity*100)
		fmt.Printf("[%s] %s (%s) - %s match\n",
			color.FormatID(m.ID),
			color.FormatType(string(m.Type)),
			color.FormatScope(m.Scope),
			color.Success(similarity))
		content := m.Content
		if len(content) > 100 {
			content = content[:97] + "..."
		}
		fmt.Printf("  %s\n\n", content)
	}

	return nil
}

func cmdEdit(args []string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vim"
		if runtime.GOOS == "windows" {
			editor = "notepad"
		}
	}

	// Get all memories
	resp, err := apiGet("/v1/memory?limit=1000")
	if err != nil {
		return err
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
	}
	json.Unmarshal(resp, &result)

	// Create temp file with memories
	tmpFile, err := os.CreateTemp("", "ctx-edit-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmpFile.Name())

	enc := json.NewEncoder(tmpFile)
	enc.SetIndent("", "  ")
	enc.Encode(result.Memories)
	tmpFile.Close()

	// Open in editor
	cmd := exec.Command(editor, tmpFile.Name())
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}

	fmt.Println("Edit complete. Use 'ctx set' to add new memories.")
	return nil
}

// Context commands

func cmdContext(args []string) error {
	// Auto-detect repo
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	params := []string{}
	if repoInfo != nil && repoInfo.Remote != "" {
		params = append(params, "repo="+repoInfo.Remote)
	}

	// Parse flags
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tool", "-t":
			if i+1 < len(args) {
				params = append(params, "tool="+args[i+1])
				i++
			}
		case "--task":
			if i+1 < len(args) {
				params = append(params, "task="+args[i+1])
				i++
			}
		case "--format", "-f":
			// Format option (json or markdown)
			i++
		}
	}

	url := "/v1/context"
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	resp, err := apiGet(url)
	if err != nil {
		return err
	}

	var ctx memory.ContextResponse
	json.Unmarshal(resp, &ctx)

	if len(ctx.Blocks) == 0 {
		fmt.Println("No context found")
		return nil
	}

	// Output as markdown
	for _, block := range ctx.Blocks {
		fmt.Printf("## %s\n\n", block.Title)
		fmt.Printf("%s\n\n", block.Content)
	}

	return nil
}

// Suggestion commands

func cmdPending(args []string) error {
	resp, err := apiGet("/v1/suggestions?status=pending")
	if err != nil {
		return err
	}

	var result struct {
		Suggestions []memory.Suggestion `json:"suggestions"`
		Count       int                 `json:"count"`
	}
	json.Unmarshal(resp, &result)

	if result.Count == 0 {
		color.Successf("No pending suggestions")
		return nil
	}

	for _, s := range result.Suggestions {
		fmt.Printf("[%s] %s (%s) from %s\n",
			color.FormatID(s.ID),
			color.FormatType(string(s.Type)),
			color.FormatScope(s.Scope),
			color.Muted(s.Source))
		fmt.Printf("  %s\n\n", s.Content)
	}

	fmt.Printf("Total: %s pending\n", color.Warning(strconv.Itoa(result.Count)))
	color.Infof("Use 'ctx approve <id>' or 'ctx reject <id>'")
	return nil
}

func cmdApprove(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx approve <id>")
	}

	_, err := apiPost("/v1/suggestions/"+args[0]+"/approve", nil)
	if err != nil {
		return err
	}

	color.Successf("Suggestion approved and saved as memory")
	return nil
}

func cmdReject(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx reject <id>")
	}

	_, err := apiPost("/v1/suggestions/"+args[0]+"/reject", nil)
	if err != nil {
		return err
	}

	color.Successf("Suggestion rejected")
	return nil
}

// Init and diagnostics

func cmdInit(args []string) error {
	cwd, _ := os.Getwd()
	repoInfo, err := git.Detect(cwd)
	if err != nil || !repoInfo.IsRepo {
		fmt.Println("Not a git repository. Initialize anyway? (y/n)")
		var answer string
		fmt.Scanln(&answer)
		if answer != "y" && answer != "Y" {
			return nil
		}
	}

	// Create .ctxd directory
	ctxdDir := ".ctxd"
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		return err
	}

	// Create project.md template
	projectMd := `---
type: project
tags: [architecture, conventions]
---

# Project Context

## Overview
<!-- Describe the project briefly -->

## Stack
<!-- List the main technologies used -->

## Conventions
<!-- List coding conventions and patterns -->

## Common Commands
<!-- Useful commands for this project -->

## Known Issues
<!-- Document known pitfalls and gotchas -->
`

	projectPath := ctxdDir + "/project.md"
	if _, err := os.Stat(projectPath); os.IsNotExist(err) {
		if err := os.WriteFile(projectPath, []byte(projectMd), 0644); err != nil {
			return err
		}
		color.Successf("Created %s", projectPath)
	}

	// Create .gitignore for private memories
	gitignorePath := ctxdDir + "/.gitignore"
	if _, err := os.Stat(gitignorePath); os.IsNotExist(err) {
		gitignore := "# Private memories (not committed)\nprivate/\n*.private.md\n"
		if err := os.WriteFile(gitignorePath, []byte(gitignore), 0644); err != nil {
			return err
		}
		color.Successf("Created %s", gitignorePath)
	}

	if repoInfo != nil && repoInfo.Remote != "" {
		scope := memory.ScopeRepo(repoInfo.Remote)
		fmt.Printf("Repo scope: %s\n", color.FormatScope(scope))
	}

	color.Successf("Project initialized! Edit .ctxd/project.md to add context.")
	return nil
}

func cmdDoctor(args []string) error {
	fmt.Println(color.Highlight("ctxd Doctor"))
	fmt.Println(color.Highlight("==========="))
	fmt.Println()

	// Check daemon
	fmt.Print("Daemon: ")
	if daemon.IsRunning() {
		cfg, _ := config.Load()
		fmt.Printf("%s on %s\n", color.Success("Running"), cfg.Address())
	} else {
		fmt.Printf("%s (start with 'ctx start')\n", color.Warning("Not running"))
	}

	// Check config directory
	fmt.Printf("Config: %s\n", color.Muted(config.ConfigDir()))
	if _, err := os.Stat(config.ConfigDir()); os.IsNotExist(err) {
		fmt.Println(color.Muted("  (will be created on first use)"))
	}

	// Check data directory
	fmt.Printf("Data:   %s\n", color.Muted(config.DataDir()))
	if _, err := os.Stat(config.DataDir()); os.IsNotExist(err) {
		fmt.Println(color.Muted("  (will be created on first use)"))
	}

	// Check current repo
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)
	fmt.Print("Git repo: ")
	if repoInfo != nil && repoInfo.IsRepo {
		fmt.Printf("%s (root: %s)\n", color.Success("Yes"), repoInfo.Root)
		if repoInfo.Remote != "" {
			scope := memory.ScopeRepo(repoInfo.Remote)
			fmt.Printf("  Remote: %s\n", repoInfo.Remote)
			fmt.Printf("  Scope:  %s\n", color.FormatScope(scope))
		}
		if repoInfo.Branch != "" {
			fmt.Printf("  Branch: %s\n", repoInfo.Branch)
		}
	} else {
		fmt.Println(color.Muted("No"))
	}

	// Check .ctxd directory
	fmt.Print(".ctxd: ")
	if _, err := os.Stat(".ctxd"); err == nil {
		fmt.Println(color.Success("Found"))
	} else {
		fmt.Printf("%s (run 'ctx init' to create)\n", color.Warning("Not found"))
	}

	// Check if we can connect to daemon
	if daemon.IsRunning() {
		fmt.Print("\nAPI Health: ")
		cfg, _ := config.Load()
		resp, err := http.Get(cfg.BaseURL() + "/health")
		if err != nil {
			fmt.Printf("%s %v\n", color.Error("Error:"), err)
		} else {
			resp.Body.Close()
			fmt.Println(color.Success("OK"))
		}
	}

	return nil
}

// Wrapper command

func cmdWrap(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx wrap <tool> [args...]")
	}

	tool := args[0]
	toolArgs := args[1:]

	// Get context
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	params := []string{"tool=" + tool}
	if repoInfo != nil && repoInfo.Remote != "" {
		params = append(params, "repo="+repoInfo.Remote)
	}

	resp, err := apiGet("/v1/context?" + strings.Join(params, "&"))
	if err != nil {
		// If daemon not running, just run the tool
		fmt.Fprintf(os.Stderr, "ctxd not available, running without context\n")
		return runTool(tool, toolArgs, "")
	}

	var ctx memory.ContextResponse
	json.Unmarshal(resp, &ctx)

	// Build context string
	var contextStr strings.Builder
	for _, block := range ctx.Blocks {
		contextStr.WriteString("## ")
		contextStr.WriteString(block.Title)
		contextStr.WriteString("\n\n")
		contextStr.WriteString(block.Content)
		contextStr.WriteString("\n\n")
	}

	return runTool(tool, toolArgs, contextStr.String())
}

func runTool(tool string, args []string, context string) error {
	// Set context as environment variable
	env := os.Environ()
	if context != "" {
		env = append(env, "CTXD_CONTEXT="+context)
	}

	cmd := exec.Command(tool, args...)
	cmd.Env = env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

// API helpers

func getBaseURL() string {
	cfg, _ := config.Load()
	return cfg.BaseURL()
}

func apiGet(path string) ([]byte, error) {
	resp, err := http.Get(getBaseURL() + path)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to ctxd: %w\nIs the daemon running? Try 'ctx start'", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		var errResp struct {
			Error string `json:"error"`
		}
		json.Unmarshal(body, &errResp)
		return nil, fmt.Errorf("%s", errResp.Error)
	}

	return body, nil
}

func apiPost(path string, data interface{}) ([]byte, error) {
	var body io.Reader
	if data != nil {
		jsonData, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(jsonData)
	}

	resp, err := http.Post(getBaseURL()+path, "application/json", body)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to ctxd: %w\nIs the daemon running? Try 'ctx start'", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 400 {
		var errResp struct {
			Error string `json:"error"`
		}
		json.Unmarshal(respBody, &errResp)
		return nil, fmt.Errorf("%s", errResp.Error)
	}

	return respBody, nil
}

func apiDelete(path string) error {
	req, err := http.NewRequest("DELETE", getBaseURL()+path, nil)
	if err != nil {
		return err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to connect to ctxd: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		var errResp struct {
			Error string `json:"error"`
		}
		json.Unmarshal(body, &errResp)
		return fmt.Errorf("%s", errResp.Error)
	}

	return nil
}

// Adapter commands

func cmdAdapters(args []string) error {
	fmt.Println("Available Adapters")
	fmt.Println("==================")
	fmt.Println()

	adapters := []struct {
		name    string
		display string
		mcp     bool
		wrap    bool
		files   string
	}{
		{"opencode", "OpenCode", true, true, ""},
		{"claude", "Claude Code", true, true, "CLAUDE.md"},
		{"codex", "Codex CLI", false, true, ""},
		{"cursor", "Cursor IDE", false, false, ".cursorrules"},
		{"aider", "Aider", false, true, ".aider.conf.yml"},
		{"cline", "Cline", true, false, ".clinerules"},
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tDISPLAY\tMCP\tWRAP\tCONFIG FILES")
	for _, a := range adapters {
		mcp := "No"
		if a.mcp {
			mcp = "Yes"
		}
		wrap := "No"
		if a.wrap {
			wrap = "Yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", a.name, a.display, mcp, wrap, a.files)
	}
	w.Flush()

	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  ctx wrap <tool> [args]  - Run tool with context")
	fmt.Println("  ctx cursor inject       - Inject into .cursorrules")
	fmt.Println("  ctx aider inject        - Inject into .aider.model.md")
	fmt.Println("  ctx cline inject        - Inject into .clinerules")
	fmt.Println("  ctx claude inject       - Inject into CLAUDE.md")

	return nil
}

func cmdCursor(args []string) error {
	if len(args) == 0 {
		fmt.Println("Cursor IDE adapter commands:")
		fmt.Println("  ctx cursor inject  - Inject context into .cursorrules")
		fmt.Println("  ctx cursor import  - Import .cursorrules to ctxd")
		fmt.Println("  ctx cursor rules   - Create .cursor/rules/ directory")
		fmt.Println("  ctx cursor help    - Show setup instructions")
		return nil
	}

	cwd, _ := os.Getwd()

	switch args[0] {
	case "inject":
		// Get context and write to .cursorrules
		ctx, err := getContextForTool("cursor")
		if err != nil {
			return err
		}
		return injectToCursorRules(cwd, ctx)

	case "import":
		fmt.Println("Importing .cursorrules...")
		// Read .cursorrules and create suggestions
		return importFromCursorRules(cwd)

	case "rules":
		fmt.Println("Creating .cursor/rules/ directory...")
		return createCursorRulesDir(cwd)

	case "help":
		fmt.Print(cursorSetupInstructions())
		return nil

	default:
		return fmt.Errorf("unknown cursor command: %s", args[0])
	}
}

func cmdAider(args []string) error {
	if len(args) == 0 {
		fmt.Println("Aider adapter commands:")
		fmt.Println("  ctx aider inject   - Inject context into .aider.model.md")
		fmt.Println("  ctx aider context  - Create .aider.context.md")
		fmt.Println("  ctx aider setup    - Create .aider.conf.yml")
		fmt.Println("  ctx aider help     - Show setup instructions")
		return nil
	}

	cwd, _ := os.Getwd()

	switch args[0] {
	case "inject":
		ctx, err := getContextForTool("aider")
		if err != nil {
			return err
		}
		return injectToAiderModel(cwd, ctx)

	case "context":
		ctx, err := getContextForTool("aider")
		if err != nil {
			return err
		}
		return writeAiderContextFile(cwd, ctx)

	case "setup":
		return createAiderConfig(cwd)

	case "help":
		fmt.Print(aiderSetupInstructions())
		return nil

	default:
		return fmt.Errorf("unknown aider command: %s", args[0])
	}
}

func cmdCline(args []string) error {
	if len(args) == 0 {
		fmt.Println("Cline adapter commands:")
		fmt.Println("  ctx cline inject  - Inject context into .clinerules")
		fmt.Println("  ctx cline import  - Import .clinerules to ctxd")
		fmt.Println("  ctx cline ignore  - Create .clineignore")
		fmt.Println("  ctx cline help    - Show setup instructions")
		return nil
	}

	cwd, _ := os.Getwd()

	switch args[0] {
	case "inject":
		ctx, err := getContextForTool("cline")
		if err != nil {
			return err
		}
		return injectToClineRules(cwd, ctx)

	case "import":
		fmt.Println("Importing .clinerules...")
		return importFromClineRules(cwd)

	case "ignore":
		return createClineIgnore(cwd)

	case "help":
		fmt.Print(clineSetupInstructions())
		return nil

	default:
		return fmt.Errorf("unknown cline command: %s", args[0])
	}
}

func cmdClaude(args []string) error {
	if len(args) == 0 {
		fmt.Println("Claude Code adapter commands:")
		fmt.Println("  ctx claude inject  - Inject context into CLAUDE.md")
		fmt.Println("  ctx claude mcp     - Show MCP setup instructions")
		fmt.Println("  ctx claude help    - Show setup instructions")
		return nil
	}

	cwd, _ := os.Getwd()

	switch args[0] {
	case "inject":
		ctx, err := getContextForTool("claude")
		if err != nil {
			return err
		}
		return injectToClaudeMD(cwd, ctx)

	case "mcp":
		fmt.Println("Add to ~/.claude/claude_desktop_config.json:")
		fmt.Println()
		fmt.Println(`{`)
		fmt.Println(`  "mcpServers": {`)
		fmt.Println(`    "ctxd": {`)
		fmt.Println(`      "command": "ctxd",`)
		fmt.Println(`      "args": ["mcp"]`)
		fmt.Println(`    }`)
		fmt.Println(`  }`)
		fmt.Println(`}`)
		return nil

	case "help":
		fmt.Print(claudeSetupInstructions())
		return nil

	default:
		return fmt.Errorf("unknown claude command: %s", args[0])
	}
}

// Helper functions for adapters

func getContextForTool(tool string) (*memory.ContextResponse, error) {
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)

	params := []string{"tool=" + tool}
	if repoInfo != nil && repoInfo.Remote != "" {
		params = append(params, "repo="+repoInfo.Remote)
	}

	resp, err := apiGet("/v1/context?" + strings.Join(params, "&"))
	if err != nil {
		return nil, err
	}

	var ctx memory.ContextResponse
	if err := json.Unmarshal(resp, &ctx); err != nil {
		return nil, err
	}

	return &ctx, nil
}

func formatContextBlocks(ctx *memory.ContextResponse, startMarker, endMarker string) string {
	if ctx == nil || len(ctx.Blocks) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(startMarker + "\n")
	sb.WriteString("# Auto-generated by ctxd. Do not edit this section.\n\n")

	for _, block := range ctx.Blocks {
		sb.WriteString("## " + block.Title + "\n\n")
		sb.WriteString(block.Content + "\n\n")
	}

	sb.WriteString(endMarker)
	return sb.String()
}

func injectToCursorRules(repoRoot string, ctx *memory.ContextResponse) error {
	rulesPath := repoRoot + "/.cursorrules"
	return injectToFile(rulesPath, ctx, "# === ctxd:start ===", "# === ctxd:end ===")
}

func injectToAiderModel(repoRoot string, ctx *memory.ContextResponse) error {
	modelPath := repoRoot + "/.aider.model.md"
	return injectToFile(modelPath, ctx, "<!-- ctxd:start -->", "<!-- ctxd:end -->")
}

func injectToClineRules(repoRoot string, ctx *memory.ContextResponse) error {
	rulesPath := repoRoot + "/.clinerules"
	return injectToFile(rulesPath, ctx, "# === ctxd:start ===", "# === ctxd:end ===")
}

func injectToClaudeMD(repoRoot string, ctx *memory.ContextResponse) error {
	claudePath := repoRoot + "/CLAUDE.md"
	return injectToFile(claudePath, ctx, "<!-- ctxd:start -->", "<!-- ctxd:end -->")
}

func injectToFile(filePath string, ctx *memory.ContextResponse, startMarker, endMarker string) error {
	existingContent := ""
	if data, err := os.ReadFile(filePath); err == nil {
		existingContent = string(data)
	}

	ctxdSection := formatContextBlocks(ctx, startMarker, endMarker)

	var newContent string
	if strings.Contains(existingContent, startMarker) {
		startIdx := strings.Index(existingContent, startMarker)
		endIdx := strings.Index(existingContent, endMarker)
		if endIdx > startIdx {
			newContent = existingContent[:startIdx] + ctxdSection + existingContent[endIdx+len(endMarker):]
		} else {
			newContent = existingContent + "\n\n" + ctxdSection
		}
	} else {
		if existingContent != "" {
			newContent = ctxdSection + "\n\n" + existingContent
		} else {
			newContent = ctxdSection
		}
	}

	if err := os.WriteFile(filePath, []byte(newContent), 0644); err != nil {
		return err
	}

	color.Successf("Injected context into %s", filePath)
	return nil
}

func writeAiderContextFile(repoRoot string, ctx *memory.ContextResponse) error {
	if ctx == nil || len(ctx.Blocks) == 0 {
		color.Infof("No context to write")
		return nil
	}

	var content strings.Builder
	content.WriteString("# Context from ctxd\n\n")

	for _, block := range ctx.Blocks {
		content.WriteString("## " + block.Title + "\n\n")
		content.WriteString(block.Content + "\n\n")
	}

	filePath := repoRoot + "/.aider.context.md"
	if err := os.WriteFile(filePath, []byte(content.String()), 0644); err != nil {
		return err
	}

	color.Successf("Created %s", filePath)
	return nil
}

func createAiderConfig(repoRoot string) error {
	configPath := repoRoot + "/.aider.conf.yml"

	config := `# Aider configuration with ctxd integration
read:
  - .aider.context.md

auto-commits: true
dirty-commits: true
`

	if err := os.WriteFile(configPath, []byte(config), 0644); err != nil {
		return err
	}

	color.Successf("Created %s", configPath)
	return nil
}

func createCursorRulesDir(repoRoot string) error {
	rulesDir := repoRoot + "/.cursor/rules"
	if err := os.MkdirAll(rulesDir, 0755); err != nil {
		return err
	}

	ctx, err := getContextForTool("cursor")
	if err != nil {
		return err
	}

	for _, block := range ctx.Blocks {
		filename := strings.ToLower(strings.ReplaceAll(block.Title, " ", "-")) + ".md"
		filePath := rulesDir + "/" + filename
		if err := os.WriteFile(filePath, []byte(block.Content), 0644); err != nil {
			return err
		}
		color.Successf("Created %s", filePath)
	}

	return nil
}

func importFromCursorRules(repoRoot string) error {
	rulesPath := repoRoot + "/.cursorrules"
	data, err := os.ReadFile(rulesPath)
	if err != nil {
		return fmt.Errorf("could not read .cursorrules: %w", err)
	}

	content := string(data)
	// Remove ctxd section
	if strings.Contains(content, "# === ctxd:start ===") {
		startIdx := strings.Index(content, "# === ctxd:start ===")
		endIdx := strings.Index(content, "# === ctxd:end ===")
		if endIdx > startIdx {
			content = content[:startIdx] + content[endIdx+len("# === ctxd:end ==="):]
		}
	}

	content = strings.TrimSpace(content)
	if content == "" {
		fmt.Println("No content to import")
		return nil
	}

	// Create suggestion
	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)
	scope := "user:*"
	if repoInfo != nil && repoInfo.Remote != "" {
		scope = memory.ScopeRepo(repoInfo.Remote)
	}

	sug := map[string]interface{}{
		"scope":   scope,
		"type":    "project",
		"content": content,
		"tags":    []string{"cursor", "imported"},
		"source":  "cursor-import",
	}

	_, err = apiPost("/v1/memory/suggest", sug)
	if err != nil {
		return err
	}

	color.Successf("Created suggestion from .cursorrules")
	color.Infof("Run 'ctx pending' to review and approve")
	return nil
}

func importFromClineRules(repoRoot string) error {
	rulesPath := repoRoot + "/.clinerules"
	data, err := os.ReadFile(rulesPath)
	if err != nil {
		return fmt.Errorf("could not read .clinerules: %w", err)
	}

	content := string(data)
	// Remove ctxd section
	if strings.Contains(content, "# === ctxd:start ===") {
		startIdx := strings.Index(content, "# === ctxd:start ===")
		endIdx := strings.Index(content, "# === ctxd:end ===")
		if endIdx > startIdx {
			content = content[:startIdx] + content[endIdx+len("# === ctxd:end ==="):]
		}
	}

	content = strings.TrimSpace(content)
	if content == "" {
		fmt.Println("No content to import")
		return nil
	}

	cwd, _ := os.Getwd()
	repoInfo, _ := git.Detect(cwd)
	scope := "user:*"
	if repoInfo != nil && repoInfo.Remote != "" {
		scope = memory.ScopeRepo(repoInfo.Remote)
	}

	sug := map[string]interface{}{
		"scope":   scope,
		"type":    "project",
		"content": content,
		"tags":    []string{"cline", "imported"},
		"source":  "cline-import",
	}

	_, err = apiPost("/v1/memory/suggest", sug)
	if err != nil {
		return err
	}

	color.Successf("Created suggestion from .clinerules")
	color.Infof("Run 'ctx pending' to review and approve")
	return nil
}

func createClineIgnore(repoRoot string) error {
	ignorePath := repoRoot + "/.clineignore"

	content := `# Cline ignore patterns
node_modules/
vendor/
.venv/
dist/
build/
.env
*.key
*.pem
`

	if err := os.WriteFile(ignorePath, []byte(content), 0644); err != nil {
		return err
	}

	color.Successf("Created %s", ignorePath)
	return nil
}

// Setup instructions

func cursorSetupInstructions() string {
	return `Cursor IDE Integration with ctxd
=================================

Option 1: Inject into .cursorrules
  ctx cursor inject

Option 2: Create .cursor/rules/ directory
  ctx cursor rules

Option 3: Import existing .cursorrules
  ctx cursor import

Files created:
  .cursorrules - Project rules
  .cursor/rules/ - Directory with separate rule files
`
}

func aiderSetupInstructions() string {
	return `Aider Integration with ctxd
===========================

Option 1: Use ctx wrap
  ctx wrap aider

Option 2: Inject into .aider.model.md
  ctx aider inject

Option 3: Create context file
  ctx aider context

Option 4: Create config
  ctx aider setup

Files created:
  .aider.context.md - Context file for --read flag
  .aider.model.md - Model instructions
  .aider.conf.yml - Aider configuration
`
}

func clineSetupInstructions() string {
	return `Cline Extension Integration with ctxd
======================================

Option 1: Inject into .clinerules
  ctx cline inject

Option 2: Import existing .clinerules
  ctx cline import

Option 3: Create .clineignore
  ctx cline ignore

MCP Setup (in VSCode settings.json):
  "cline.mcpServers": {
    "ctxd": {
      "command": "ctxd",
      "args": ["mcp"]
    }
  }

Files created:
  .clinerules - Project rules
  .clineignore - Files to ignore
`
}

func claudeSetupInstructions() string {
	return `Claude Code Integration with ctxd
==================================

Option 1: MCP Server (Recommended)
  Add to ~/.claude/claude_desktop_config.json:
  {
    "mcpServers": {
      "ctxd": {
        "command": "ctxd",
        "args": ["mcp"]
      }
    }
  }

Option 2: Inject into CLAUDE.md
  ctx claude inject

Option 3: Use ctx wrap
  ctx wrap claude "your prompt"

Files created:
  CLAUDE.md - Project context file
`
}

// Unused but shows version
var _ = strconv.Itoa

// Export format for memories
type ExportData struct {
	Version    string          `json:"version"`
	ExportedAt time.Time       `json:"exported_at"`
	Memories   []memory.Memory `json:"memories"`
	Count      int             `json:"count"`
}

func cmdExport(args []string) error {
	// Parse flags
	outputPath := ""
	scope := ""
	format := "json"

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o", "--output":
			if i+1 < len(args) {
				outputPath = args[i+1]
				i++
			}
		case "-s", "--scope":
			if i+1 < len(args) {
				scope = args[i+1]
				i++
			}
		case "-f", "--format":
			if i+1 < len(args) {
				format = args[i+1]
				i++
			}
		}
	}

	// Fetch all memories
	params := []string{}
	if scope != "" {
		params = append(params, "scope="+scope)
	}
	params = append(params, "limit=10000")

	url := "/v1/memory"
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	resp, err := apiGet(url)
	if err != nil {
		return err
	}

	var result struct {
		Memories []memory.Memory `json:"memories"`
		Count    int             `json:"count"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return err
	}

	exportData := ExportData{
		Version:    version,
		ExportedAt: time.Now(),
		Memories:   result.Memories,
		Count:      result.Count,
	}

	var output []byte
	switch format {
	case "json":
		output, err = json.MarshalIndent(exportData, "", "  ")
		if err != nil {
			return err
		}
	case "md", "markdown":
		var sb strings.Builder
		sb.WriteString("# ctxd Memory Export\n\n")
		sb.WriteString(fmt.Sprintf("Exported: %s\n", time.Now().Format(time.RFC3339)))
		sb.WriteString(fmt.Sprintf("Count: %d memories\n\n", result.Count))

		for _, m := range result.Memories {
			sb.WriteString(fmt.Sprintf("## %s (%s)\n\n", m.Type, m.Scope))
			sb.WriteString(fmt.Sprintf("**ID:** %s\n", m.ID))
			if len(m.Tags) > 0 {
				sb.WriteString(fmt.Sprintf("**Tags:** %s\n", strings.Join(m.Tags, ", ")))
			}
			sb.WriteString(fmt.Sprintf("**Updated:** %s\n\n", m.UpdatedAt.Format("2006-01-02 15:04:05")))
			sb.WriteString(m.Content)
			sb.WriteString("\n\n---\n\n")
		}
		output = []byte(sb.String())
	default:
		return fmt.Errorf("unknown format: %s (use 'json' or 'md')", format)
	}

	// Output to file or stdout
	if outputPath != "" {
		if err := os.WriteFile(outputPath, output, 0644); err != nil {
			return err
		}
		color.Successf("Exported %d memories to %s", result.Count, outputPath)
	} else {
		fmt.Print(string(output))
	}

	return nil
}

func cmdImport(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx import <file> [--dry-run] [--scope <scope>]")
	}

	inputPath := args[0]
	dryRun := false
	overrideScope := ""

	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--dry-run", "-n":
			dryRun = true
		case "--scope", "-s":
			if i+1 < len(args) {
				overrideScope = args[i+1]
				i++
			}
		}
	}

	// Read the input file
	data, err := os.ReadFile(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read file: %w", err)
	}

	// Parse the export data
	var exportData ExportData
	if err := json.Unmarshal(data, &exportData); err != nil {
		return fmt.Errorf("failed to parse file (expected JSON export format): %w", err)
	}

	if dryRun {
		color.Infof("Dry run: would import %d memories", len(exportData.Memories))
		for _, m := range exportData.Memories {
			scope := m.Scope
			if overrideScope != "" {
				scope = overrideScope
			}
			content := m.Content
			if len(content) > 50 {
				content = content[:47] + "..."
			}
			fmt.Printf("  [%s] %s: %s\n", color.FormatScope(scope), color.FormatType(string(m.Type)), content)
		}
		return nil
	}

	// Import each memory
	imported := 0
	failed := 0

	for _, m := range exportData.Memories {
		if overrideScope != "" {
			m.Scope = overrideScope
		}

		// Clear the ID so a new one is generated
		m.ID = ""
		m.CreatedAt = time.Time{}
		m.UpdatedAt = time.Time{}

		_, err := apiPost("/v1/memory", m)
		if err != nil {
			color.Errorf("Failed to import memory: %v", err)
			failed++
		} else {
			imported++
		}
	}

	if failed > 0 {
		color.Warningf("Imported %d memories (%d failed)", imported, failed)
	} else {
		color.Successf("Imported %d memories", imported)
	}

	return nil
}

// Session commands - the core of ctxd

func cmdSession(args []string) error {
	if len(args) == 0 {
		fmt.Println("Session commands:")
		fmt.Println("  ctx session list      List recent sessions")
		fmt.Println("  ctx session context   Get merged session context")
		fmt.Println("  ctx session push      Push a session update (for testing)")
		fmt.Println("  ctx session get <id>  Get a specific session")
		fmt.Println("  ctx session end <id>  End a session")
		return nil
	}

	switch args[0] {
	case "list", "ls":
		return cmdSessionList(args[1:])
	case "context", "ctx":
		return cmdSessionContext(args[1:])
	case "push":
		return cmdSessionPush(args[1:])
	case "get":
		return cmdSessionGet(args[1:])
	case "end":
		return cmdSessionEnd(args[1:])
	default:
		return fmt.Errorf("unknown session command: %s", args[0])
	}
}

func cmdSessionList(args []string) error {
	// Parse flags
	repo := ""
	tool := ""
	limit := 10

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--repo", "-r":
			if i+1 < len(args) {
				repo = args[i+1]
				i++
			}
		case "--tool", "-t":
			if i+1 < len(args) {
				tool = args[i+1]
				i++
			}
		case "--limit", "-n":
			if i+1 < len(args) {
				if n, err := strconv.Atoi(args[i+1]); err == nil {
					limit = n
				}
				i++
			}
		}
	}

	// Auto-detect repo if not provided
	if repo == "" {
		cwd, _ := os.Getwd()
		repoInfo, _ := git.Detect(cwd)
		if repoInfo != nil && repoInfo.Remote != "" {
			repo = repoInfo.Remote
		}
	}

	// Build query
	params := []string{fmt.Sprintf("limit=%d", limit)}
	if repo != "" {
		params = append(params, "repo="+repo)
	}
	if tool != "" {
		params = append(params, "tool="+tool)
	}

	resp, err := apiGet("/v1/session?" + strings.Join(params, "&"))
	if err != nil {
		return err
	}

	var result struct {
		Sessions []struct {
			ID        string    `json:"id"`
			Tool      string    `json:"tool"`
			Repo      string    `json:"repo"`
			Branch    string    `json:"branch"`
			Status    string    `json:"status"`
			StartedAt time.Time `json:"started_at"`
			UpdatedAt time.Time `json:"updated_at"`
			Task      *struct {
				Description string `json:"description"`
				Status      string `json:"status"`
			} `json:"task,omitempty"`
		} `json:"sessions"`
		Count int `json:"count"`
	}

	if err := json.Unmarshal(resp, &result); err != nil {
		return err
	}

	if result.Count == 0 {
		color.Infof("No sessions found")
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, color.TableHeader("ID", "TOOL", "STATUS", "TASK", "UPDATED"))

	for _, s := range result.Sessions {
		task := "-"
		if s.Task != nil && s.Task.Description != "" {
			task = s.Task.Description
			if len(task) > 40 {
				task = task[:37] + "..."
			}
		}

		status := s.Status
		switch status {
		case "active":
			status = color.Success(status)
		case "completed":
			status = color.Muted(status)
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			color.FormatID(s.ID),
			s.Tool,
			status,
			task,
			color.Muted(s.UpdatedAt.Format("2006-01-02 15:04")),
		)
	}
	w.Flush()

	fmt.Printf("\nTotal: %s sessions\n", color.Highlight(strconv.Itoa(result.Count)))
	return nil
}

func cmdSessionContext(args []string) error {
	// Parse flags
	repo := ""
	tool := ""
	includeConversation := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--repo", "-r":
			if i+1 < len(args) {
				repo = args[i+1]
				i++
			}
		case "--tool", "-t":
			if i+1 < len(args) {
				tool = args[i+1]
				i++
			}
		case "--conversation", "-c":
			includeConversation = true
		}
	}

	// Auto-detect repo if not provided
	if repo == "" {
		cwd, _ := os.Getwd()
		repoInfo, _ := git.Detect(cwd)
		if repoInfo != nil && repoInfo.Remote != "" {
			repo = repoInfo.Remote
		}
	}

	// Build query
	params := []string{}
	if repo != "" {
		params = append(params, "repo="+repo)
	}
	if tool != "" {
		params = append(params, "tool="+tool)
	}
	if includeConversation {
		params = append(params, "include_conversation=true")
	}

	url := "/v1/session/context"
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	resp, err := apiGet(url)
	if err != nil {
		return err
	}

	var result struct {
		ActiveSession *struct {
			ID   string `json:"id"`
			Tool string `json:"tool"`
			Task *struct {
				Description string   `json:"description"`
				Status      string   `json:"status"`
				Progress    string   `json:"progress,omitempty"`
				NextSteps   []string `json:"next_steps,omitempty"`
			} `json:"task,omitempty"`
		} `json:"active_session,omitempty"`
		CurrentTask *struct {
			Description string   `json:"description"`
			Status      string   `json:"status"`
			Progress    string   `json:"progress,omitempty"`
			NextSteps   []string `json:"next_steps,omitempty"`
		} `json:"current_task,omitempty"`
		KeyDecisions []struct {
			What string `json:"what"`
			Why  string `json:"why,omitempty"`
		} `json:"key_decisions,omitempty"`
		Learnings []struct {
			Category string `json:"category"`
			Content  string `json:"content"`
		} `json:"learnings,omitempty"`
		OpenErrors []struct {
			Error   string `json:"error"`
			Context string `json:"context,omitempty"`
		} `json:"open_errors,omitempty"`
		ContextBlock string `json:"context_block"`
	}

	if err := json.Unmarshal(resp, &result); err != nil {
		return err
	}

	// Print the context block (formatted markdown)
	fmt.Println(result.ContextBlock)

	return nil
}

func cmdSessionPush(args []string) error {
	// Parse flags - this is mainly for testing
	tool := "ctx-cli"
	repo := ""
	taskDesc := ""
	learning := ""
	decision := ""
	errorMsg := ""

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tool", "-t":
			if i+1 < len(args) {
				tool = args[i+1]
				i++
			}
		case "--repo", "-r":
			if i+1 < len(args) {
				repo = args[i+1]
				i++
			}
		case "--task":
			if i+1 < len(args) {
				taskDesc = args[i+1]
				i++
			}
		case "--learning":
			if i+1 < len(args) {
				learning = args[i+1]
				i++
			}
		case "--decision":
			if i+1 < len(args) {
				decision = args[i+1]
				i++
			}
		case "--error":
			if i+1 < len(args) {
				errorMsg = args[i+1]
				i++
			}
		}
	}

	// Auto-detect repo if not provided
	if repo == "" {
		cwd, _ := os.Getwd()
		repoInfo, _ := git.Detect(cwd)
		if repoInfo != nil && repoInfo.Remote != "" {
			repo = repoInfo.Remote
		}
	}

	// Build push payload
	push := map[string]interface{}{
		"tool": tool,
		"repo": repo,
	}

	if taskDesc != "" {
		push["task"] = map[string]string{
			"description": taskDesc,
			"status":      "in_progress",
		}
	}

	if learning != "" {
		push["learnings"] = []map[string]interface{}{
			{
				"category":  "general",
				"content":   learning,
				"timestamp": time.Now(),
			},
		}
	}

	if decision != "" {
		push["decisions"] = []map[string]interface{}{
			{
				"what":      decision,
				"timestamp": time.Now(),
			},
		}
	}

	if errorMsg != "" {
		push["errors"] = []map[string]interface{}{
			{
				"error":     errorMsg,
				"timestamp": time.Now(),
			},
		}
	}

	resp, err := apiPost("/v1/session/push", push)
	if err != nil {
		return err
	}

	var result struct {
		SessionID string    `json:"session_id"`
		Status    string    `json:"status"`
		UpdatedAt time.Time `json:"updated_at"`
	}
	json.Unmarshal(resp, &result)

	color.Successf("Session updated: %s", color.FormatID(result.SessionID))
	return nil
}

func cmdSessionGet(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx session get <id>")
	}

	resp, err := apiGet("/v1/session/" + args[0])
	if err != nil {
		return err
	}

	var session struct {
		ID        string    `json:"id"`
		Tool      string    `json:"tool"`
		Repo      string    `json:"repo"`
		Branch    string    `json:"branch"`
		Status    string    `json:"status"`
		StartedAt time.Time `json:"started_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Task      *struct {
			Description string   `json:"description"`
			Status      string   `json:"status"`
			Progress    string   `json:"progress,omitempty"`
			Blockers    []string `json:"blockers,omitempty"`
			NextSteps   []string `json:"next_steps,omitempty"`
		} `json:"task,omitempty"`
		Decisions []struct {
			What string `json:"what"`
			Why  string `json:"why,omitempty"`
		} `json:"decisions,omitempty"`
		Learnings []struct {
			Category string `json:"category"`
			Content  string `json:"content"`
		} `json:"learnings,omitempty"`
		FileChanges []struct {
			Path    string `json:"path"`
			Action  string `json:"action"`
			Summary string `json:"summary,omitempty"`
		} `json:"file_changes,omitempty"`
		Errors []struct {
			Error      string `json:"error"`
			Context    string `json:"context,omitempty"`
			Resolution string `json:"resolution,omitempty"`
		} `json:"errors,omitempty"`
	}

	if err := json.Unmarshal(resp, &session); err != nil {
		return err
	}

	fmt.Printf("%s %s\n", color.Muted("ID:"), color.FormatID(session.ID))
	fmt.Printf("%s %s\n", color.Muted("Tool:"), session.Tool)
	fmt.Printf("%s %s\n", color.Muted("Repo:"), session.Repo)
	if session.Branch != "" {
		fmt.Printf("%s %s\n", color.Muted("Branch:"), session.Branch)
	}
	fmt.Printf("%s %s\n", color.Muted("Status:"), session.Status)
	fmt.Printf("%s %s\n", color.Muted("Started:"), session.StartedAt.Format(time.RFC3339))
	fmt.Printf("%s %s\n", color.Muted("Updated:"), session.UpdatedAt.Format(time.RFC3339))

	if session.Task != nil {
		fmt.Printf("\n%s\n", color.Highlight("Task:"))
		fmt.Printf("  %s\n", session.Task.Description)
		fmt.Printf("  Status: %s\n", session.Task.Status)
		if session.Task.Progress != "" {
			fmt.Printf("  Progress: %s\n", session.Task.Progress)
		}
		if len(session.Task.NextSteps) > 0 {
			fmt.Printf("  Next steps:\n")
			for _, step := range session.Task.NextSteps {
				fmt.Printf("    - %s\n", step)
			}
		}
	}

	if len(session.Decisions) > 0 {
		fmt.Printf("\n%s\n", color.Highlight("Decisions:"))
		for _, d := range session.Decisions {
			fmt.Printf("  - %s", d.What)
			if d.Why != "" {
				fmt.Printf(" (%s)", d.Why)
			}
			fmt.Println()
		}
	}

	if len(session.Learnings) > 0 {
		fmt.Printf("\n%s\n", color.Highlight("Learnings:"))
		for _, l := range session.Learnings {
			fmt.Printf("  - [%s] %s\n", l.Category, l.Content)
		}
	}

	if len(session.FileChanges) > 0 {
		fmt.Printf("\n%s\n", color.Highlight("File Changes:"))
		for _, f := range session.FileChanges {
			fmt.Printf("  - %s: %s", f.Action, f.Path)
			if f.Summary != "" {
				fmt.Printf(" (%s)", f.Summary)
			}
			fmt.Println()
		}
	}

	if len(session.Errors) > 0 {
		fmt.Printf("\n%s\n", color.Highlight("Errors:"))
		for _, e := range session.Errors {
			fmt.Printf("  - %s", e.Error)
			if e.Resolution != "" {
				fmt.Printf(" [resolved: %s]", e.Resolution)
			}
			fmt.Println()
		}
	}

	return nil
}

func cmdSessionEnd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ctx session end <id>")
	}

	_, err := apiPost("/v1/session/"+args[0]+"/end", nil)
	if err != nil {
		return err
	}

	color.Successf("Session ended: %s", args[0])
	return nil
}

// Proxy commands

func cmdProxy(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: ctx proxy <start|stop|status|captured>")
	}

	switch args[0] {
	case "start":
		return cmdProxyStart(args[1:])
	case "stop":
		return cmdProxyStop(args[1:])
	case "status":
		return cmdProxyStatus(args[1:])
	case "captured":
		return cmdProxyCaptured(args[1:])
	default:
		return fmt.Errorf("unknown proxy command: %s", args[0])
	}
}

const proxyPort = "9852"
const proxyAddr = "127.0.0.1:" + proxyPort

func isProxyRunning() bool {
	resp, err := http.Get("http://" + proxyAddr + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func cmdProxyStart(args []string) error {
	if isProxyRunning() {
		color.Infof("Proxy is already running on %s", proxyAddr)
		return nil
	}

	// Start proxy in background
	// For now, start it in foreground mode for testing
	// In production, this should spawn a background process like the daemon

	foreground := false
	for _, arg := range args {
		if arg == "--foreground" || arg == "-f" {
			foreground = true
		}
	}

	if foreground {
		color.Infof("Starting proxy on %s (foreground mode)", proxyAddr)
		fmt.Println()
		fmt.Println("To capture context, configure your AI tools:")
		fmt.Printf("  export ANTHROPIC_BASE_URL=http://%s\n", proxyAddr)
		fmt.Printf("  export OPENAI_BASE_URL=http://%s\n", proxyAddr)
		fmt.Println()

		p, err := proxy.NewProxy(proxyAddr)
		if err != nil {
			return err
		}

		// Connect to session store
		p.OnCapture(func(ctx *proxy.CapturedContext) {
			// When context is captured, also push to session store
			color.Successf("Captured %d tokens from %s (%d files)", ctx.TokenCount, ctx.Tool, len(ctx.Files))
		})

		return p.Start()
	}

	// Background mode - spawn a process
	// For now, tell user to run in foreground
	color.Warningf("Background proxy not yet implemented.")
	color.Infof("Run with --foreground flag: ctx proxy start --foreground")
	fmt.Println()
	fmt.Println("Or add to your shell profile:")
	fmt.Printf("  export ANTHROPIC_BASE_URL=http://%s\n", proxyAddr)
	fmt.Printf("  export OPENAI_BASE_URL=http://%s\n", proxyAddr)

	return nil
}

func cmdProxyStop(args []string) error {
	if !isProxyRunning() {
		color.Infof("Proxy is not running")
		return nil
	}

	// For foreground mode, user needs to Ctrl+C
	color.Infof("Proxy is running. Use Ctrl+C to stop if running in foreground.")
	return nil
}

func cmdProxyStatus(args []string) error {
	if isProxyRunning() {
		color.Successf("Proxy is running on %s", proxyAddr)

		// Get some stats
		resp, err := http.Get("http://" + proxyAddr + "/v1/captured")
		if err == nil {
			defer resp.Body.Close()
			var result struct {
				Count int `json:"count"`
			}
			json.NewDecoder(resp.Body).Decode(&result)
			fmt.Printf("Captured contexts: %d\n", result.Count)
		}
	} else {
		color.Warningf("Proxy is not running")
		fmt.Println()
		fmt.Println("Start with: ctx proxy start --foreground")
	}

	return nil
}

func cmdProxyCaptured(args []string) error {
	if !isProxyRunning() {
		return fmt.Errorf("proxy is not running. Start with: ctx proxy start --foreground")
	}

	// Build query
	params := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--repo", "-r":
			if i+1 < len(args) {
				params = append(params, "repo="+args[i+1])
				i++
			}
		case "--tool", "-t":
			if i+1 < len(args) {
				params = append(params, "tool="+args[i+1])
				i++
			}
		}
	}

	url := "http://" + proxyAddr + "/v1/captured"
	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result struct {
		Contexts []struct {
			ID         string    `json:"id"`
			Tool       string    `json:"tool"`
			Provider   string    `json:"provider"`
			Model      string    `json:"model"`
			TokenCount int       `json:"token_count"`
			Timestamp  time.Time `json:"timestamp"`
			Files      []struct {
				Path string `json:"path"`
			} `json:"files"`
		} `json:"contexts"`
		Count int `json:"count"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if result.Count == 0 {
		color.Infof("No contexts captured yet")
		fmt.Println()
		fmt.Println("Make sure your AI tool is configured to use the proxy:")
		fmt.Printf("  export ANTHROPIC_BASE_URL=http://%s\n", proxyAddr)
		return nil
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, color.TableHeader("ID", "TOOL", "PROVIDER", "MODEL", "TOKENS", "FILES", "TIME"))

	for _, ctx := range result.Contexts {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%d\t%s\n",
			color.FormatID(ctx.ID),
			ctx.Tool,
			ctx.Provider,
			ctx.Model,
			ctx.TokenCount,
			len(ctx.Files),
			color.Muted(ctx.Timestamp.Format("15:04:05")),
		)
	}
	w.Flush()

	fmt.Printf("\nTotal: %s captured contexts\n", color.Highlight(strconv.Itoa(result.Count)))
	return nil
}

// Hook commands - for AI CLI tool integration

func cmdHook(args []string) error {
	if len(args) == 0 {
		fmt.Println("Hook commands for AI CLI tool integration:")
		fmt.Println()
		fmt.Println("  ctx hook context   Output context for hook consumption")
		fmt.Println("  ctx hook setup     Setup hooks for an AI CLI tool")
		fmt.Println("  ctx hook capture   Capture context from hook event")
		fmt.Println("  ctx hook test      Test hook integration")
		fmt.Println()
		fmt.Println("Usage with Claude Code:")
		fmt.Println("  Add to .claude/settings.json:")
		fmt.Println("  {")
		fmt.Println("    \"hooks\": {")
		fmt.Println("      \"user_prompt_submit\": [")
		fmt.Println("        {")
		fmt.Println("          \"matcher\": \"\",")
		fmt.Println("          \"hooks\": [{")
		fmt.Println("            \"type\": \"command\",")
		fmt.Println("            \"command\": \"ctx hook context\"")
		fmt.Println("          }]")
		fmt.Println("        }")
		fmt.Println("      ]")
		fmt.Println("    }")
		fmt.Println("  }")
		return nil
	}

	switch args[0] {
	case "context":
		return cmdHookContext(args[1:])
	case "setup":
		return cmdHookSetup(args[1:])
	case "capture":
		return cmdHookCapture(args[1:])
	case "test":
		return cmdHookTest(args[1:])
	default:
		return fmt.Errorf("unknown hook command: %s", args[0])
	}
}

// cmdHookContext outputs context to stdout for hook consumption.
// This is the main command that AI CLI tools call via their hook system.
func cmdHookContext(args []string) error {
	// Parse flags
	format := "markdown"
	tool := "claude"
	repo := ""

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--format", "-f":
			if i+1 < len(args) {
				format = args[i+1]
				i++
			}
		case "--tool", "-t":
			if i+1 < len(args) {
				tool = args[i+1]
				i++
			}
		case "--repo", "-r":
			if i+1 < len(args) {
				repo = args[i+1]
				i++
			}
		}
	}

	// Auto-detect repo if not provided
	if repo == "" {
		cwd, _ := os.Getwd()
		repoInfo, _ := git.Detect(cwd)
		if repoInfo != nil && repoInfo.Remote != "" {
			repo = repoInfo.Remote
		}
	}

	// Build query
	params := []string{fmt.Sprintf("format=%s", format)}
	if tool != "" {
		params = append(params, "tool="+tool)
	}
	if repo != "" {
		params = append(params, "repo="+repo)
	}

	// Try to get from daemon
	cfg, err := config.Load()
	if err == nil {
		resp, err := http.Get(cfg.BaseURL() + "/v1/hook/context?" + strings.Join(params, "&"))
		if err == nil {
			defer resp.Body.Close()
			body, _ := io.ReadAll(resp.Body)
			// Output directly to stdout for hook consumption
			fmt.Print(string(body))
			return nil
		}
	}

	// Fallback: if daemon not running, output a message
	// This allows graceful degradation
	fmt.Println("<!-- ctxd daemon not running. Start with: ctx start -->")
	return nil
}

// cmdHookSetup sets up hooks for a specific AI CLI tool.
func cmdHookSetup(args []string) error {
	if len(args) == 0 {
		fmt.Println("Setup hooks for an AI CLI tool:")
		fmt.Println()
		fmt.Println("  ctx hook setup claude     Setup hooks for Claude Code")
		fmt.Println("  ctx hook setup opencode   Setup hooks for OpenCode")
		fmt.Println("  ctx hook setup cursor     Setup hooks for Cursor")
		fmt.Println("  ctx hook setup aider      Setup hooks for Aider")
		fmt.Println()
		return nil
	}

	tool := args[0]
	switch tool {
	case "claude":
		return setupClaudeCodeHooks()
	case "opencode":
		return setupOpenCodeHooks()
	case "cursor":
		color.Infof("Cursor uses .cursorrules file instead of hooks.")
		color.Infof("Use 'ctx cursor inject' to inject context.")
		return nil
	case "aider":
		color.Infof("Aider uses read files instead of hooks.")
		color.Infof("Use 'ctx aider context' to create .aider.context.md")
		return nil
	default:
		return fmt.Errorf("unknown tool: %s", tool)
	}
}

func setupClaudeCodeHooks() error {
	// Find ctx executable path
	ctxPath, err := os.Executable()
	if err != nil {
		ctxPath = "ctx"
	}

	// Determine settings path
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("could not find home directory: %w", err)
	}

	var settingsPath string
	switch runtime.GOOS {
	case "windows":
		settingsPath = fmt.Sprintf("%s\\.claude\\settings.json", home)
	case "darwin":
		settingsPath = fmt.Sprintf("%s/.claude/settings.json", home)
	default:
		settingsPath = fmt.Sprintf("%s/.claude/settings.json", home)
	}

	// Create the directory if it doesn't exist
	settingsDir := strings.TrimSuffix(settingsPath, "settings.json")
	if err := os.MkdirAll(settingsDir, 0755); err != nil {
		return fmt.Errorf("failed to create .claude directory: %w", err)
	}

	// Read existing settings or create new
	var settings map[string]interface{}
	if data, err := os.ReadFile(settingsPath); err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			settings = make(map[string]interface{})
		}
	} else {
		settings = make(map[string]interface{})
	}

	// Add hooks configuration
	hookCommand := fmt.Sprintf("%s hook context", ctxPath)
	captureCommand := fmt.Sprintf("%s hook capture --tool claude", ctxPath)

	hooks := map[string]interface{}{
		"user_prompt_submit": []map[string]interface{}{
			{
				"matcher": "",
				"hooks": []map[string]interface{}{
					{
						"type":    "command",
						"command": hookCommand,
						"timeout": 5000,
					},
				},
			},
		},
	}

	settings["hooks"] = hooks

	// Also show the capture hook as info (requires different setup)
	color.Infof("Capture command (for post-response hooks): %s", captureCommand)

	// Write settings back
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(settingsPath, data, 0644); err != nil {
		return err
	}

	color.Successf("Claude Code hooks configured in %s", settingsPath)
	fmt.Println()
	fmt.Println("The following hook was added:")
	fmt.Printf("  user_prompt_submit: %s\n", hookCommand)
	fmt.Println()
	fmt.Println("This will inject ctxd context into every prompt you send.")
	fmt.Println()
	fmt.Println("Make sure ctxd daemon is running:")
	fmt.Println("  ctx start")

	return nil
}

func setupOpenCodeHooks() error {
	color.Infof("OpenCode uses a plugin system. See plugins/opencode/ for the plugin.")
	fmt.Println()
	fmt.Println("To install the OpenCode plugin:")
	fmt.Println("  1. Copy plugins/opencode/index.ts to your OpenCode plugins directory")
	fmt.Println("  2. Or add to your OpenCode configuration")
	fmt.Println()
	fmt.Println("The plugin will automatically:")
	fmt.Println("  - Inject context into prompts")
	fmt.Println("  - Capture session data after responses")
	return nil
}

// cmdHookCapture captures context from hook events.
func cmdHookCapture(args []string) error {
	// Parse flags
	tool := "claude"
	repo := ""
	event := "hook"
	taskDesc := ""
	learning := ""
	decision := ""
	errorMsg := ""

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tool", "-t":
			if i+1 < len(args) {
				tool = args[i+1]
				i++
			}
		case "--repo", "-r":
			if i+1 < len(args) {
				repo = args[i+1]
				i++
			}
		case "--event", "-e":
			if i+1 < len(args) {
				event = args[i+1]
				i++
			}
		case "--task":
			if i+1 < len(args) {
				taskDesc = args[i+1]
				i++
			}
		case "--learning":
			if i+1 < len(args) {
				learning = args[i+1]
				i++
			}
		case "--decision":
			if i+1 < len(args) {
				decision = args[i+1]
				i++
			}
		case "--error":
			if i+1 < len(args) {
				errorMsg = args[i+1]
				i++
			}
		}
	}

	// Auto-detect repo if not provided
	if repo == "" {
		cwd, _ := os.Getwd()
		repoInfo, _ := git.Detect(cwd)
		if repoInfo != nil && repoInfo.Remote != "" {
			repo = repoInfo.Remote
		}
	}

	// Build capture payload
	capture := map[string]interface{}{
		"tool":  tool,
		"repo":  repo,
		"event": event,
	}

	if taskDesc != "" {
		capture["task"] = map[string]string{
			"description": taskDesc,
			"status":      "in_progress",
		}
	}

	if learning != "" {
		capture["learning"] = map[string]interface{}{
			"category":  "general",
			"content":   learning,
			"timestamp": time.Now(),
		}
	}

	if decision != "" {
		capture["decision"] = map[string]interface{}{
			"what":      decision,
			"timestamp": time.Now(),
		}
	}

	if errorMsg != "" {
		capture["error"] = map[string]interface{}{
			"error":     errorMsg,
			"timestamp": time.Now(),
		}
	}

	resp, err := apiPost("/v1/hook/capture", capture)
	if err != nil {
		// Silent failure for hooks - don't disrupt the AI tool
		return nil
	}

	var result struct {
		Captured  bool   `json:"captured"`
		SessionID string `json:"session_id"`
	}
	json.Unmarshal(resp, &result)

	if result.Captured {
		// Output minimal feedback for hooks
		fmt.Printf("captured: %s\n", result.SessionID)
	}

	return nil
}

// cmdHookTest tests the hook integration.
func cmdHookTest(args []string) error {
	fmt.Println(color.Highlight("Testing ctxd hook integration"))
	fmt.Println(color.Highlight("=============================="))
	fmt.Println()

	// Check if daemon is running
	fmt.Print("Daemon: ")
	if daemon.IsRunning() {
		cfg, _ := config.Load()
		fmt.Printf("%s on %s\n", color.Success("Running"), cfg.Address())
	} else {
		fmt.Printf("%s (start with 'ctx start')\n", color.Warning("Not running"))
		return nil
	}

	// Test hook context endpoint
	fmt.Print("\nHook context endpoint: ")
	cfg, _ := config.Load()
	resp, err := http.Get(cfg.BaseURL() + "/v1/hook/context?tool=test")
	if err != nil {
		fmt.Printf("%s %v\n", color.Error("Error:"), err)
	} else {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			fmt.Println(color.Success("OK"))

			// Show sample output
			body, _ := io.ReadAll(resp.Body)
			content := string(body)
			if len(content) > 200 {
				content = content[:200] + "..."
			}
			fmt.Println()
			fmt.Println("Sample output:")
			fmt.Println(color.Muted("---"))
			fmt.Println(content)
			fmt.Println(color.Muted("---"))
		} else {
			fmt.Printf("%s status %d\n", color.Warning("Warning:"), resp.StatusCode)
		}
	}

	// Test capture endpoint
	fmt.Print("\nHook capture endpoint: ")
	testCapture := map[string]interface{}{
		"tool":  "test",
		"event": "test",
	}
	captureResp, err := apiPost("/v1/hook/capture", testCapture)
	if err != nil {
		fmt.Printf("%s %v\n", color.Error("Error:"), err)
	} else {
		var result struct {
			Captured bool `json:"captured"`
		}
		json.Unmarshal(captureResp, &result)
		if result.Captured {
			fmt.Println(color.Success("OK"))
		} else {
			fmt.Println(color.Warning("No capture"))
		}
	}

	// Show hook command
	ctxPath, _ := os.Executable()
	fmt.Println()
	fmt.Println("Hook command for AI tools:")
	fmt.Printf("  %s hook context\n", ctxPath)
	fmt.Println()
	fmt.Println("Test it manually:")
	fmt.Printf("  %s hook context --format markdown\n", ctxPath)

	return nil
}
