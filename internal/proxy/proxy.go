// Package proxy provides an LLM API proxy that captures context automatically.
//
// Instead of AI tools manually pushing context to ctxd, they can route their
// API calls through this proxy. The proxy:
// 1. Forwards requests to the real LLM API (Anthropic, OpenAI, etc.)
// 2. Captures the full context (system prompt, messages, files)
// 3. Stores it for other tools to use
//
// Usage:
//  1. Start proxy: ctx proxy start
//  2. Configure tool to use proxy:
//     - Set ANTHROPIC_BASE_URL=http://localhost:9852
//     - Or set OPENAI_BASE_URL=http://localhost:9852
//  3. Use tool normally - context is captured automatically
//
// Other tools can then retrieve this context without re-reading files.
package proxy

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// CapturedContext represents context captured from an API call.
type CapturedContext struct {
	ID        string    `json:"id"`
	Tool      string    `json:"tool"`     // Detected from user-agent or header
	Repo      string    `json:"repo"`     // From X-Repo header or detected
	Provider  string    `json:"provider"` // anthropic, openai, etc.
	Model     string    `json:"model"`    // claude-3-5-sonnet, gpt-4, etc.
	Timestamp time.Time `json:"timestamp"`

	// The good stuff - full context
	SystemPrompt string            `json:"system_prompt,omitempty"`
	Messages     []CapturedMessage `json:"messages"`
	TokenCount   int               `json:"token_count,omitempty"`

	// Extracted information
	Files       []ExtractedFile `json:"files,omitempty"`       // Files mentioned in context
	Codeblocks  []string        `json:"codeblocks,omitempty"`  // Code snippets
	Directories []string        `json:"directories,omitempty"` // Directory structures
}

// CapturedMessage is a message from the conversation.
type CapturedMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// For multi-part content (images, tool use, etc.)
	Parts []ContentPart `json:"parts,omitempty"`
}

// ContentPart represents part of a message (text, image, tool_use, etc.)
type ContentPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// Tool use
	ToolName  string                 `json:"tool_name,omitempty"`
	ToolInput map[string]interface{} `json:"tool_input,omitempty"`
	// Tool result
	ToolResult string `json:"tool_result,omitempty"`
}

// ExtractedFile represents a file found in the context.
type ExtractedFile struct {
	Path    string `json:"path"`
	Content string `json:"content,omitempty"` // Full or partial content
	Lines   int    `json:"lines,omitempty"`
}

// Proxy intercepts LLM API calls and captures context.
type Proxy struct {
	listenAddr string
	server     *http.Server

	// Target APIs
	anthropicURL  *url.URL
	openaiURL     *url.URL
	openrouterURL *url.URL

	// Storage
	mu       sync.RWMutex
	contexts map[string]*CapturedContext // id -> context
	byRepo   map[string][]string         // repo -> context IDs
	byTool   map[string][]string         // tool -> context IDs

	// Callbacks
	onCapture func(*CapturedContext)
}

// NewProxy creates a new LLM API proxy.
func NewProxy(listenAddr string) (*Proxy, error) {
	anthropicURL, _ := url.Parse("https://api.anthropic.com")
	openaiURL, _ := url.Parse("https://api.openai.com")
	openrouterURL, _ := url.Parse("https://openrouter.ai")

	return &Proxy{
		listenAddr:    listenAddr,
		anthropicURL:  anthropicURL,
		openaiURL:     openaiURL,
		openrouterURL: openrouterURL,
		contexts:      make(map[string]*CapturedContext),
		byRepo:        make(map[string][]string),
		byTool:        make(map[string][]string),
	}, nil
}

// OnCapture sets a callback for when context is captured.
func (p *Proxy) OnCapture(fn func(*CapturedContext)) {
	p.onCapture = fn
}

// Start starts the proxy server.
func (p *Proxy) Start() error {
	mux := http.NewServeMux()

	// Anthropic API routes
	mux.HandleFunc("/v1/messages", p.handleAnthropicMessages)

	// OpenAI API routes (also used by OpenRouter)
	mux.HandleFunc("/v1/chat/completions", p.handleOpenAICompletions)

	// OpenRouter uses /api/v1/chat/completions
	mux.HandleFunc("/api/v1/chat/completions", p.handleOpenRouterCompletions)

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"status": "ok", "type": "proxy"})
	})

	// Context retrieval
	mux.HandleFunc("/v1/captured", p.handleListCaptured)
	mux.HandleFunc("/v1/captured/latest", p.handleLatestCaptured)

	p.server = &http.Server{
		Addr:    p.listenAddr,
		Handler: mux,
	}

	log.Printf("Proxy listening on %s", p.listenAddr)
	log.Printf("Forwarding to: Anthropic, OpenAI, OpenRouter")
	return p.server.ListenAndServe()
}

// Stop stops the proxy server.
func (p *Proxy) Stop() error {
	if p.server != nil {
		return p.server.Close()
	}
	return nil
}

// handleAnthropicMessages proxies Anthropic API calls and captures context.
func (p *Proxy) handleAnthropicMessages(w http.ResponseWriter, r *http.Request) {
	// Read the request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read request", http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	// Parse and capture context
	var req AnthropicRequest
	if err := json.Unmarshal(body, &req); err == nil {
		go p.captureAnthropicContext(r, &req)
	}

	// Forward to Anthropic
	proxy := httputil.NewSingleHostReverseProxy(p.anthropicURL)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = p.anthropicURL.Scheme
		req.URL.Host = p.anthropicURL.Host
		req.Host = p.anthropicURL.Host
	}
	proxy.ServeHTTP(w, r)
}

// handleOpenAICompletions proxies OpenAI API calls and captures context.
func (p *Proxy) handleOpenAICompletions(w http.ResponseWriter, r *http.Request) {
	// Read the request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read request", http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	// Parse and capture context
	var req OpenAIRequest
	if err := json.Unmarshal(body, &req); err == nil {
		go p.captureOpenAIContext(r, &req, "openai")
	}

	// Forward to OpenAI
	proxy := httputil.NewSingleHostReverseProxy(p.openaiURL)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = p.openaiURL.Scheme
		req.URL.Host = p.openaiURL.Host
		req.Host = p.openaiURL.Host
	}
	proxy.ServeHTTP(w, r)
}

// handleOpenRouterCompletions proxies OpenRouter API calls and captures context.
func (p *Proxy) handleOpenRouterCompletions(w http.ResponseWriter, r *http.Request) {
	// Read the request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read request", http.StatusBadRequest)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	// Parse and capture context (OpenRouter uses OpenAI format)
	var req OpenAIRequest
	if err := json.Unmarshal(body, &req); err == nil {
		go p.captureOpenAIContext(r, &req, "openrouter")
	}

	// Forward to OpenRouter
	proxy := httputil.NewSingleHostReverseProxy(p.openrouterURL)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = p.openrouterURL.Scheme
		req.URL.Host = p.openrouterURL.Host
		req.Host = p.openrouterURL.Host
		req.URL.Path = "/api/v1/chat/completions"
	}
	proxy.ServeHTTP(w, r)
}

// AnthropicRequest is the Anthropic messages API request format.
type AnthropicRequest struct {
	Model     string `json:"model"`
	MaxTokens int    `json:"max_tokens"`
	System    any    `json:"system,omitempty"` // string or []ContentBlock
	Messages  []struct {
		Role    string `json:"role"`
		Content any    `json:"content"` // string or []ContentBlock
	} `json:"messages"`
}

// OpenAIRequest is the OpenAI chat completions API request format.
type OpenAIRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content any    `json:"content"` // string or []ContentPart
	} `json:"messages"`
}

func (p *Proxy) captureAnthropicContext(r *http.Request, req *AnthropicRequest) {
	ctx := &CapturedContext{
		ID:        generateContextID(),
		Provider:  "anthropic",
		Model:     req.Model,
		Timestamp: time.Now(),
	}

	// Detect tool from headers
	ctx.Tool = detectTool(r)
	ctx.Repo = r.Header.Get("X-Repo")

	// Extract system prompt
	switch s := req.System.(type) {
	case string:
		ctx.SystemPrompt = s
	case []interface{}:
		// Array of content blocks
		var parts []string
		for _, block := range s {
			if m, ok := block.(map[string]interface{}); ok {
				if text, ok := m["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		ctx.SystemPrompt = strings.Join(parts, "\n")
	}

	// Extract messages
	for _, msg := range req.Messages {
		cm := CapturedMessage{Role: msg.Role}
		switch c := msg.Content.(type) {
		case string:
			cm.Content = c
		case []interface{}:
			// Array of content blocks
			var parts []string
			for _, block := range c {
				if m, ok := block.(map[string]interface{}); ok {
					if text, ok := m["text"].(string); ok {
						parts = append(parts, text)
					}
				}
			}
			cm.Content = strings.Join(parts, "\n")
		}
		ctx.Messages = append(ctx.Messages, cm)
	}

	// Estimate token count (rough: 4 chars = 1 token)
	totalChars := len(ctx.SystemPrompt)
	for _, m := range ctx.Messages {
		totalChars += len(m.Content)
	}
	ctx.TokenCount = totalChars / 4

	// Extract files from context
	ctx.Files = extractFiles(ctx.SystemPrompt, ctx.Messages)

	p.store(ctx)
}

func (p *Proxy) captureOpenAIContext(r *http.Request, req *OpenAIRequest, provider string) {
	ctx := &CapturedContext{
		ID:        generateContextID(),
		Provider:  provider,
		Model:     req.Model,
		Timestamp: time.Now(),
	}

	// Detect tool from headers
	ctx.Tool = detectTool(r)
	ctx.Repo = r.Header.Get("X-Repo")

	// Extract messages
	for _, msg := range req.Messages {
		cm := CapturedMessage{Role: msg.Role}
		if msg.Role == "system" {
			ctx.SystemPrompt = contentToString(msg.Content)
		}
		cm.Content = contentToString(msg.Content)
		ctx.Messages = append(ctx.Messages, cm)
	}

	// Estimate token count
	totalChars := len(ctx.SystemPrompt)
	for _, m := range ctx.Messages {
		totalChars += len(m.Content)
	}
	ctx.TokenCount = totalChars / 4

	// Extract files from context
	ctx.Files = extractFiles(ctx.SystemPrompt, ctx.Messages)

	p.store(ctx)
}

func (p *Proxy) store(ctx *CapturedContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.contexts[ctx.ID] = ctx
	if ctx.Repo != "" {
		p.byRepo[ctx.Repo] = append([]string{ctx.ID}, p.byRepo[ctx.Repo]...)
	}
	if ctx.Tool != "" {
		p.byTool[ctx.Tool] = append([]string{ctx.ID}, p.byTool[ctx.Tool]...)
	}

	// Keep only last 100 contexts per repo
	if ctx.Repo != "" && len(p.byRepo[ctx.Repo]) > 100 {
		p.byRepo[ctx.Repo] = p.byRepo[ctx.Repo][:100]
	}

	if p.onCapture != nil {
		go p.onCapture(ctx)
	}

	log.Printf("Captured context: %s (tool=%s, tokens=%d, files=%d)",
		ctx.ID, ctx.Tool, ctx.TokenCount, len(ctx.Files))
}

func (p *Proxy) handleListCaptured(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	tool := r.URL.Query().Get("tool")
	limit := 10

	p.mu.RLock()
	defer p.mu.RUnlock()

	var ids []string
	if repo != "" {
		ids = p.byRepo[repo]
	} else if tool != "" {
		ids = p.byTool[tool]
	} else {
		for id := range p.contexts {
			ids = append(ids, id)
		}
	}

	if len(ids) > limit {
		ids = ids[:limit]
	}

	var contexts []*CapturedContext
	for _, id := range ids {
		if ctx := p.contexts[id]; ctx != nil {
			contexts = append(contexts, ctx)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"contexts": contexts,
		"count":    len(contexts),
	})
}

func (p *Proxy) handleLatestCaptured(w http.ResponseWriter, r *http.Request) {
	repo := r.URL.Query().Get("repo")
	tool := r.URL.Query().Get("tool")

	p.mu.RLock()
	defer p.mu.RUnlock()

	var latest *CapturedContext
	var latestTime time.Time

	for _, ctx := range p.contexts {
		if repo != "" && ctx.Repo != repo {
			continue
		}
		if tool != "" && ctx.Tool != tool {
			continue
		}
		if ctx.Timestamp.After(latestTime) {
			latest = ctx
			latestTime = ctx.Timestamp
		}
	}

	if latest == nil {
		http.Error(w, "no context found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(latest)
}

// GetLatestContext returns the most recent captured context for a repo.
func (p *Proxy) GetLatestContext(repo string) *CapturedContext {
	p.mu.RLock()
	defer p.mu.RUnlock()

	ids := p.byRepo[repo]
	if len(ids) == 0 {
		return nil
	}
	return p.contexts[ids[0]]
}

// Helper functions

func generateContextID() string {
	hash := sha256.Sum256([]byte(time.Now().String()))
	return hex.EncodeToString(hash[:8])
}

func detectTool(r *http.Request) string {
	// Check custom header first
	if tool := r.Header.Get("X-Tool"); tool != "" {
		return tool
	}

	// Check user agent
	ua := strings.ToLower(r.Header.Get("User-Agent"))
	switch {
	case strings.Contains(ua, "opencode"):
		return "opencode"
	case strings.Contains(ua, "claude"):
		return "claude"
	case strings.Contains(ua, "cursor"):
		return "cursor"
	case strings.Contains(ua, "aider"):
		return "aider"
	case strings.Contains(ua, "codex"):
		return "codex"
	}

	return "unknown"
}

func contentToString(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []interface{}:
		var parts []string
		for _, part := range c {
			if m, ok := part.(map[string]interface{}); ok {
				if text, ok := m["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// extractFiles parses context to find file contents.
func extractFiles(systemPrompt string, messages []CapturedMessage) []ExtractedFile {
	var files []ExtractedFile
	seen := make(map[string]bool)

	// Common patterns for file contents in AI tool context:
	// - <file path="...">content</file>
	// - ```path/to/file.go\ncontent```
	// - File: path/to/file.go\n---\ncontent

	allContent := systemPrompt
	for _, m := range messages {
		allContent += "\n" + m.Content
	}

	// Pattern 1: XML-style file tags
	// <file path="src/main.go">...</file>
	// This is a simple extraction, could be more sophisticated
	lines := strings.Split(allContent, "\n")
	var currentFile *ExtractedFile
	var inFile bool
	var fileContent strings.Builder

	for _, line := range lines {
		if strings.HasPrefix(line, "<file path=\"") {
			// Extract path
			start := strings.Index(line, "\"") + 1
			end := strings.LastIndex(line, "\"")
			if start > 0 && end > start {
				path := line[start:end]
				if !seen[path] {
					currentFile = &ExtractedFile{Path: path}
					inFile = true
					fileContent.Reset()
					seen[path] = true
				}
			}
		} else if strings.HasPrefix(line, "</file>") && currentFile != nil {
			currentFile.Content = fileContent.String()
			currentFile.Lines = strings.Count(currentFile.Content, "\n") + 1
			files = append(files, *currentFile)
			currentFile = nil
			inFile = false
		} else if inFile {
			fileContent.WriteString(line)
			fileContent.WriteString("\n")
		}
	}

	return files
}

// Compress compresses context for storage.
func (c *CapturedContext) Compress() ([]byte, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(data); err != nil {
		return nil, err
	}
	gz.Close()

	return buf.Bytes(), nil
}

// Decompress decompresses stored context.
func DecompressContext(data []byte) (*CapturedContext, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gz.Close()

	decompressed, err := io.ReadAll(gz)
	if err != nil {
		return nil, err
	}

	var ctx CapturedContext
	if err := json.Unmarshal(decompressed, &ctx); err != nil {
		return nil, err
	}

	return &ctx, nil
}
