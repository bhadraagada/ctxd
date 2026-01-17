package adapters

import (
	"testing"
)

func TestRegistry(t *testing.T) {
	// Verify all expected adapters are registered
	expected := []string{"opencode", "claude", "codex", "cursor", "aider", "cline"}

	for _, name := range expected {
		if _, ok := Registry[name]; !ok {
			t.Errorf("expected adapter %s to be in registry", name)
		}
	}
}

func TestListAdapters(t *testing.T) {
	adapters := ListAdapters()

	if len(adapters) != 6 {
		t.Errorf("expected 6 adapters, got %d", len(adapters))
	}

	// Check that all expected adapters are present
	expected := map[string]bool{
		"opencode": false,
		"claude":   false,
		"codex":    false,
		"cursor":   false,
		"aider":    false,
		"cline":    false,
	}

	for _, name := range adapters {
		if _, ok := expected[name]; ok {
			expected[name] = true
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("adapter %s not found in ListAdapters()", name)
		}
	}
}

func TestGetAdapterInfo(t *testing.T) {
	tests := []struct {
		name          string
		expectFound   bool
		expectMCP     bool
		expectWrap    bool
		expectDisplay string
	}{
		{"opencode", true, true, true, "OpenCode"},
		{"claude", true, true, true, "Claude Code"},
		{"codex", true, false, true, "Codex CLI"},
		{"cursor", true, false, false, "Cursor IDE"},
		{"aider", true, false, true, "Aider"},
		{"cline", true, true, false, "Cline"},
		{"nonexistent", false, false, false, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, found := GetAdapterInfo(tt.name)

			if found != tt.expectFound {
				t.Errorf("GetAdapterInfo(%s) found = %v, want %v", tt.name, found, tt.expectFound)
			}

			if !found {
				return
			}

			if info.SupportsMCP != tt.expectMCP {
				t.Errorf("GetAdapterInfo(%s).SupportsMCP = %v, want %v", tt.name, info.SupportsMCP, tt.expectMCP)
			}

			if info.SupportsWrap != tt.expectWrap {
				t.Errorf("GetAdapterInfo(%s).SupportsWrap = %v, want %v", tt.name, info.SupportsWrap, tt.expectWrap)
			}

			if info.DisplayName != tt.expectDisplay {
				t.Errorf("GetAdapterInfo(%s).DisplayName = %v, want %v", tt.name, info.DisplayName, tt.expectDisplay)
			}
		})
	}
}

func TestMCPAdapters(t *testing.T) {
	mcpAdapters := MCPAdapters()

	// Expected MCP adapters: opencode, claude, cline
	expected := map[string]bool{
		"opencode": false,
		"claude":   false,
		"cline":    false,
	}

	for _, name := range mcpAdapters {
		if _, ok := expected[name]; ok {
			expected[name] = true
		} else {
			t.Errorf("unexpected MCP adapter: %s", name)
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("expected MCP adapter %s not found", name)
		}
	}
}

func TestWrapAdapters(t *testing.T) {
	wrapAdapters := WrapAdapters()

	// Expected wrap adapters: opencode, claude, codex, aider
	expected := map[string]bool{
		"opencode": false,
		"claude":   false,
		"codex":    false,
		"aider":    false,
	}

	for _, name := range wrapAdapters {
		if _, ok := expected[name]; ok {
			expected[name] = true
		} else {
			t.Errorf("unexpected wrap adapter: %s", name)
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("expected wrap adapter %s not found", name)
		}
	}
}

func TestGetAdapter(t *testing.T) {
	// Test that GetAdapter returns non-nil adapters for all known tools
	tools := []string{"opencode", "claude", "codex", "cursor", "aider", "cline"}

	for _, tool := range tools {
		adapter := GetAdapter(tool, nil)
		if adapter == nil {
			t.Errorf("GetAdapter(%s) returned nil", tool)
		}
	}

	// Test fallback to opencode for unknown tool
	adapter := GetAdapter("unknown-tool", nil)
	if adapter == nil {
		t.Error("GetAdapter for unknown tool should return fallback adapter")
	}
}

func TestAdapterInfoConfigFiles(t *testing.T) {
	tests := []struct {
		name   string
		expect []string
	}{
		{"opencode", []string{}},
		{"claude", []string{"CLAUDE.md"}},
		{"cursor", []string{".cursorrules", ".cursor/rules/"}},
		{"aider", []string{".aider.conf.yml", ".aider.model.md", ".aider.context.md"}},
		{"cline", []string{".clinerules", ".clineignore"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, found := GetAdapterInfo(tt.name)
			if !found {
				t.Fatalf("adapter %s not found", tt.name)
			}

			if len(info.ConfigFiles) != len(tt.expect) {
				t.Errorf("expected %d config files, got %d", len(tt.expect), len(info.ConfigFiles))
				return
			}

			for i, file := range tt.expect {
				if info.ConfigFiles[i] != file {
					t.Errorf("config file %d: expected %s, got %s", i, file, info.ConfigFiles[i])
				}
			}
		})
	}
}
