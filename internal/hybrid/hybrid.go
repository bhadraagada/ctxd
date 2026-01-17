// Package hybrid provides support for .ctxd/ directory markdown files.
package hybrid

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/opencode-ai/ctxd/internal/memory"
)

// FileMemory represents a memory loaded from a .ctxd/ file.
type FileMemory struct {
	Path     string
	Memory   memory.Memory
	Checksum string
}

// Loader loads memories from .ctxd/ directories.
type Loader struct {
	rootDir string
}

// NewLoader creates a new Loader for the given repository root.
func NewLoader(rootDir string) *Loader {
	return &Loader{rootDir: rootDir}
}

// CtxdDir returns the path to the .ctxd directory.
func (l *Loader) CtxdDir() string {
	return filepath.Join(l.rootDir, ".ctxd")
}

// Exists checks if the .ctxd directory exists.
func (l *Loader) Exists() bool {
	info, err := os.Stat(l.CtxdDir())
	return err == nil && info.IsDir()
}

// LoadAll loads all memories from the .ctxd directory.
func (l *Loader) LoadAll() ([]FileMemory, error) {
	if !l.Exists() {
		return nil, nil
	}

	var memories []FileMemory

	err := filepath.Walk(l.CtxdDir(), func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories and hidden files
		if info.IsDir() {
			// Skip private directory
			if info.Name() == "private" {
				return filepath.SkipDir
			}
			return nil
		}

		// Skip non-markdown files
		if !strings.HasSuffix(info.Name(), ".md") {
			return nil
		}

		// Skip private files
		if strings.HasSuffix(info.Name(), ".private.md") {
			return nil
		}

		// Parse the file
		fm, err := l.parseFile(path)
		if err != nil {
			// Skip files that can't be parsed
			return nil
		}

		memories = append(memories, *fm)
		return nil
	})

	return memories, err
}

// parseFile parses a markdown file with optional YAML frontmatter.
func (l *Loader) parseFile(path string) (*FileMemory, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	// Check for frontmatter
	var inFrontmatter bool
	var frontmatter []string
	var content strings.Builder
	var lineNum int

	for scanner.Scan() {
		line := scanner.Text()
		lineNum++

		if lineNum == 1 && line == "---" {
			inFrontmatter = true
			continue
		}

		if inFrontmatter {
			if line == "---" {
				inFrontmatter = false
				continue
			}
			frontmatter = append(frontmatter, line)
			continue
		}

		if content.Len() > 0 {
			content.WriteString("\n")
		}
		content.WriteString(line)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	// Parse frontmatter
	memType := memory.TypeProject
	var tags []string

	for _, line := range frontmatter {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "type:") {
			typeStr := strings.TrimSpace(strings.TrimPrefix(line, "type:"))
			if memory.IsValidType(typeStr) {
				memType = memory.Type(typeStr)
			}
		}

		if strings.HasPrefix(line, "tags:") {
			tagsStr := strings.TrimSpace(strings.TrimPrefix(line, "tags:"))
			// Parse YAML array format: [tag1, tag2]
			tagsStr = strings.Trim(tagsStr, "[]")
			for _, tag := range strings.Split(tagsStr, ",") {
				tag = strings.TrimSpace(tag)
				if tag != "" {
					tags = append(tags, tag)
				}
			}
		}
	}

	// Get relative path for ID
	relPath, _ := filepath.Rel(l.CtxdDir(), path)

	// Get file info for timestamps
	info, _ := os.Stat(path)

	fm := &FileMemory{
		Path: path,
		Memory: memory.Memory{
			ID:         "file:" + relPath,
			Type:       memType,
			Content:    strings.TrimSpace(content.String()),
			Tags:       tags,
			Source:     ".ctxd/" + relPath,
			Confidence: 1.0,
			CreatedAt:  info.ModTime(),
			UpdatedAt:  info.ModTime(),
		},
	}

	return fm, nil
}

// LoadForScope loads memories from .ctxd/ and sets the appropriate scope.
func (l *Loader) LoadForScope(repoScope string) ([]memory.Memory, error) {
	fileMemories, err := l.LoadAll()
	if err != nil {
		return nil, err
	}

	memories := make([]memory.Memory, len(fileMemories))
	for i, fm := range fileMemories {
		m := fm.Memory
		m.Scope = repoScope
		memories[i] = m
	}

	return memories, nil
}

// WriteMemory writes a memory to a file in the .ctxd directory.
func (l *Loader) WriteMemory(m memory.Memory, filename string) error {
	if err := os.MkdirAll(l.CtxdDir(), 0755); err != nil {
		return err
	}

	path := filepath.Join(l.CtxdDir(), filename)

	var content strings.Builder

	// Write frontmatter
	content.WriteString("---\n")
	content.WriteString("type: ")
	content.WriteString(string(m.Type))
	content.WriteString("\n")

	if len(m.Tags) > 0 {
		content.WriteString("tags: [")
		content.WriteString(strings.Join(m.Tags, ", "))
		content.WriteString("]\n")
	}

	content.WriteString("---\n\n")
	content.WriteString(m.Content)
	content.WriteString("\n")

	return os.WriteFile(path, []byte(content.String()), 0644)
}

// SuggestFilename suggests a filename for a memory based on its type and content.
func SuggestFilename(m memory.Memory) string {
	// Use type as base
	base := string(m.Type)

	// Add first tag if available
	if len(m.Tags) > 0 {
		base = base + "-" + sanitizeFilename(m.Tags[0])
	}

	// Add timestamp for uniqueness
	timestamp := time.Now().Format("20060102")

	return base + "-" + timestamp + ".md"
}

// sanitizeFilename removes invalid characters from a filename.
func sanitizeFilename(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "\\", "-")

	var result strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			result.WriteRune(r)
		}
	}

	return result.String()
}
