package hybrid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencode-ai/ctxd/internal/memory"
)

func TestLoaderExists(t *testing.T) {
	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	loader := NewLoader(tmpDir)

	// Should not exist initially
	if loader.Exists() {
		t.Error("expected .ctxd to not exist")
	}

	// Create .ctxd directory
	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Should exist now
	if !loader.Exists() {
		t.Error("expected .ctxd to exist")
	}
}

func TestLoaderCtxdDir(t *testing.T) {
	loader := NewLoader("/path/to/repo")
	expected := filepath.Join("/path/to/repo", ".ctxd")
	if loader.CtxdDir() != expected {
		t.Errorf("expected %s, got %s", expected, loader.CtxdDir())
	}
}

func TestLoaderLoadAll(t *testing.T) {
	// Create temp directory with .ctxd structure
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create a markdown file with frontmatter
	projectMd := `---
type: project
tags: [go, testing]
---

# Test Project

This is a test project for ctxd.
`
	if err := os.WriteFile(filepath.Join(ctxdDir, "project.md"), []byte(projectMd), 0644); err != nil {
		t.Fatal(err)
	}

	// Create another markdown file without frontmatter
	notesMd := `# Notes

Some notes without frontmatter.
`
	if err := os.WriteFile(filepath.Join(ctxdDir, "notes.md"), []byte(notesMd), 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(tmpDir)
	memories, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(memories) != 2 {
		t.Fatalf("expected 2 memories, got %d", len(memories))
	}

	// Find the project.md memory
	var projectMem *FileMemory
	for i := range memories {
		if strings.Contains(memories[i].Path, "project.md") {
			projectMem = &memories[i]
			break
		}
	}

	if projectMem == nil {
		t.Fatal("project.md memory not found")
	}

	if projectMem.Memory.Type != memory.TypeProject {
		t.Errorf("expected type project, got %s", projectMem.Memory.Type)
	}

	if len(projectMem.Memory.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(projectMem.Memory.Tags))
	}

	if !strings.Contains(projectMem.Memory.Content, "Test Project") {
		t.Error("content should contain 'Test Project'")
	}
}

func TestLoaderSkipsPrivateFiles(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create a regular file
	if err := os.WriteFile(filepath.Join(ctxdDir, "public.md"), []byte("# Public"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a private file (should be skipped)
	if err := os.WriteFile(filepath.Join(ctxdDir, "secrets.private.md"), []byte("# Secrets"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create private directory (should be skipped)
	privateDir := filepath.Join(ctxdDir, "private")
	if err := os.MkdirAll(privateDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(privateDir, "hidden.md"), []byte("# Hidden"), 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(tmpDir)
	memories, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	// Should only load the public file
	if len(memories) != 1 {
		t.Fatalf("expected 1 memory, got %d", len(memories))
	}

	if !strings.Contains(memories[0].Path, "public.md") {
		t.Error("expected public.md to be loaded")
	}
}

func TestLoaderSkipsNonMarkdown(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create markdown file
	if err := os.WriteFile(filepath.Join(ctxdDir, "readme.md"), []byte("# README"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create non-markdown files (should be skipped)
	if err := os.WriteFile(filepath.Join(ctxdDir, "config.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ctxdDir, ".gitignore"), []byte("*.log"), 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(tmpDir)
	memories, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(memories) != 1 {
		t.Fatalf("expected 1 memory, got %d", len(memories))
	}
}

func TestLoaderLoadForScope(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(ctxdDir, "test.md"), []byte("# Test"), 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(tmpDir)
	scope := "repo:github.com/test/repo"
	memories, err := loader.LoadForScope(scope)
	if err != nil {
		t.Fatalf("LoadForScope failed: %v", err)
	}

	if len(memories) != 1 {
		t.Fatalf("expected 1 memory, got %d", len(memories))
	}

	if memories[0].Scope != scope {
		t.Errorf("expected scope %s, got %s", scope, memories[0].Scope)
	}
}

func TestLoaderWriteMemory(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	loader := NewLoader(tmpDir)

	m := memory.Memory{
		Type:    memory.TypeRule,
		Content: "Always use gofmt",
		Tags:    []string{"go", "formatting"},
	}

	if err := loader.WriteMemory(m, "rule-formatting.md"); err != nil {
		t.Fatalf("WriteMemory failed: %v", err)
	}

	// Verify file was created
	filePath := filepath.Join(loader.CtxdDir(), "rule-formatting.md")
	data, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatalf("failed to read file: %v", err)
	}

	content := string(data)

	// Check frontmatter
	if !strings.Contains(content, "type: rule") {
		t.Error("file should contain type frontmatter")
	}
	if !strings.Contains(content, "tags: [go, formatting]") {
		t.Error("file should contain tags frontmatter")
	}
	if !strings.Contains(content, "Always use gofmt") {
		t.Error("file should contain memory content")
	}
}

func TestSuggestFilename(t *testing.T) {
	tests := []struct {
		name     string
		memory   memory.Memory
		contains []string
	}{
		{
			name: "basic memory",
			memory: memory.Memory{
				Type: memory.TypeProject,
			},
			contains: []string{"project", ".md"},
		},
		{
			name: "memory with tag",
			memory: memory.Memory{
				Type: memory.TypeRule,
				Tags: []string{"testing"},
			},
			contains: []string{"rule", "testing", ".md"},
		},
		{
			name: "memory with complex tag",
			memory: memory.Memory{
				Type: memory.TypeFact,
				Tags: []string{"API Design"},
			},
			contains: []string{"fact", "api-design", ".md"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := SuggestFilename(tt.memory)
			for _, s := range tt.contains {
				if !strings.Contains(filename, s) {
					t.Errorf("filename %s should contain %s", filename, s)
				}
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"simple", "simple"},
		{"With Spaces", "with-spaces"},
		{"path/to/file", "path-to-file"},
		{"UPPERCASE", "uppercase"},
		{"special!@#$chars", "specialchars"},
		{"numbers123", "numbers123"},
		{"under_score", "under_score"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := sanitizeFilename(tt.input)
			if result != tt.expected {
				t.Errorf("sanitizeFilename(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestLoaderLoadAllEmptyDir(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Don't create .ctxd directory
	loader := NewLoader(tmpDir)
	memories, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if memories != nil && len(memories) != 0 {
		t.Errorf("expected nil or empty slice, got %d memories", len(memories))
	}
}

func TestLoaderParseFrontmatterTypes(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "hybrid-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	ctxdDir := filepath.Join(tmpDir, ".ctxd")
	if err := os.MkdirAll(ctxdDir, 0755); err != nil {
		t.Fatal(err)
	}

	types := []memory.Type{
		memory.TypePreference,
		memory.TypeProject,
		memory.TypeRule,
		memory.TypeFact,
		memory.TypeTrap,
		memory.TypeSnippet,
		memory.TypeSession,
	}

	for _, memType := range types {
		content := "---\ntype: " + string(memType) + "\n---\n\nContent for " + string(memType)
		filename := string(memType) + ".md"
		if err := os.WriteFile(filepath.Join(ctxdDir, filename), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	loader := NewLoader(tmpDir)
	memories, err := loader.LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	if len(memories) != len(types) {
		t.Fatalf("expected %d memories, got %d", len(types), len(memories))
	}

	// Verify each type was parsed correctly
	typeCount := make(map[memory.Type]int)
	for _, fm := range memories {
		typeCount[fm.Memory.Type]++
	}

	for _, memType := range types {
		if typeCount[memType] != 1 {
			t.Errorf("expected 1 memory of type %s, got %d", memType, typeCount[memType])
		}
	}
}
