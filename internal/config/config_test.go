package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()

	if cfg.Server.Port != 9851 {
		t.Errorf("Expected port 9851, got %d", cfg.Server.Port)
	}

	if cfg.Server.Host != "127.0.0.1" {
		t.Errorf("Expected host 127.0.0.1, got %s", cfg.Server.Host)
	}

	if !cfg.Storage.HybridMode {
		t.Error("Expected HybridMode to be true")
	}

	if cfg.Security.EncryptionEnabled {
		t.Error("Expected EncryptionEnabled to be false by default")
	}

	if len(cfg.Security.DenyPatterns) == 0 {
		t.Error("Expected default deny patterns")
	}
}

func TestAddress(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 9851,
		},
	}

	addr := cfg.Address()
	if addr != "127.0.0.1:9851" {
		t.Errorf("Expected 127.0.0.1:9851, got %s", addr)
	}
}

func TestBaseURL(t *testing.T) {
	cfg := &Config{
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 9851,
		},
	}

	url := cfg.BaseURL()
	if url != "http://127.0.0.1:9851" {
		t.Errorf("Expected http://127.0.0.1:9851, got %s", url)
	}
}

func TestConfigDir(t *testing.T) {
	dir := ConfigDir()

	if dir == "" {
		t.Error("ConfigDir should not be empty")
	}

	// Check it contains "ctxd"
	if filepath.Base(dir) != "ctxd" {
		t.Errorf("ConfigDir should end with 'ctxd', got %s", dir)
	}
}

func TestDataDir(t *testing.T) {
	dir := DataDir()

	if dir == "" {
		t.Error("DataDir should not be empty")
	}

	// Check it contains "ctxd"
	if filepath.Base(dir) != "ctxd" {
		t.Errorf("DataDir should end with 'ctxd', got %s", dir)
	}
}

func TestConfigPath(t *testing.T) {
	path := ConfigPath()

	if path == "" {
		t.Error("ConfigPath should not be empty")
	}

	if filepath.Base(path) != "config.toml" {
		t.Errorf("ConfigPath should end with 'config.toml', got %s", path)
	}
}

func TestPidPath(t *testing.T) {
	path := PidPath()

	if path == "" {
		t.Error("PidPath should not be empty")
	}

	if filepath.Base(path) != "ctxd.pid" {
		t.Errorf("PidPath should end with 'ctxd.pid', got %s", path)
	}
}

func TestLogPath(t *testing.T) {
	path := LogPath()

	if path == "" {
		t.Error("LogPath should not be empty")
	}

	if filepath.Base(path) != "ctxd.log" {
		t.Errorf("LogPath should end with 'ctxd.log', got %s", path)
	}
}

func TestEnsureDirs(t *testing.T) {
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origData := os.Getenv("XDG_DATA_HOME")
	origAppData := os.Getenv("APPDATA")
	origLocalAppData := os.Getenv("LOCALAPPDATA")

	// Create temp directory
	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Set env vars to use temp directory
	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", filepath.Join(tmpDir, "appdata"))
		os.Setenv("LOCALAPPDATA", filepath.Join(tmpDir, "localappdata"))
	} else {
		os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, "config"))
		os.Setenv("XDG_DATA_HOME", filepath.Join(tmpDir, "data"))
	}

	// Restore env vars after test
	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
			os.Setenv("LOCALAPPDATA", origLocalAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
			os.Setenv("XDG_DATA_HOME", origData)
		}
	}()

	err = EnsureDirs()
	if err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}

	// Verify directories were created
	configDir := ConfigDir()
	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		t.Errorf("Config directory was not created: %s", configDir)
	}

	dataDir := DataDir()
	if _, err := os.Stat(dataDir); os.IsNotExist(err) {
		t.Errorf("Data directory was not created: %s", dataDir)
	}
}

func TestLoadDefault(t *testing.T) {
	// Load should return defaults when config file doesn't exist
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origAppData := os.Getenv("APPDATA")

	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", tmpDir)
	} else {
		os.Setenv("XDG_CONFIG_HOME", tmpDir)
	}

	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
		}
	}()

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Should have default values
	if cfg.Server.Port != 9851 {
		t.Errorf("Expected default port 9851, got %d", cfg.Server.Port)
	}
}

func TestLoadFromFile(t *testing.T) {
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origAppData := os.Getenv("APPDATA")

	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", tmpDir)
	} else {
		os.Setenv("XDG_CONFIG_HOME", tmpDir)
	}

	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
		}
	}()

	// Create config directory and file
	configDir := ConfigDir()
	os.MkdirAll(configDir, 0755)

	configContent := `[server]
port = 8080
host = "0.0.0.0"

[storage]
hybrid_mode = false

[security]
encryption_enabled = true
auto_approve_types = ["session", "fact"]
`

	if err := os.WriteFile(ConfigPath(), []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if cfg.Server.Port != 8080 {
		t.Errorf("Expected port 8080, got %d", cfg.Server.Port)
	}

	if cfg.Server.Host != "0.0.0.0" {
		t.Errorf("Expected host 0.0.0.0, got %s", cfg.Server.Host)
	}

	if cfg.Storage.HybridMode {
		t.Error("Expected HybridMode to be false")
	}

	if !cfg.Security.EncryptionEnabled {
		t.Error("Expected EncryptionEnabled to be true")
	}

	if len(cfg.Security.AutoApproveTypes) != 2 {
		t.Errorf("Expected 2 auto-approve types, got %d", len(cfg.Security.AutoApproveTypes))
	}
}

func TestSave(t *testing.T) {
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origData := os.Getenv("XDG_DATA_HOME")
	origAppData := os.Getenv("APPDATA")
	origLocalAppData := os.Getenv("LOCALAPPDATA")

	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", filepath.Join(tmpDir, "appdata"))
		os.Setenv("LOCALAPPDATA", filepath.Join(tmpDir, "localappdata"))
	} else {
		os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, "config"))
		os.Setenv("XDG_DATA_HOME", filepath.Join(tmpDir, "data"))
	}

	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
			os.Setenv("LOCALAPPDATA", origLocalAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
			os.Setenv("XDG_DATA_HOME", origData)
		}
	}()

	cfg := &Config{
		Server: ServerConfig{
			Port: 9999,
			Host: "localhost",
		},
		Storage: StorageConfig{
			HybridMode: true,
		},
		Security: SecurityConfig{
			AutoApproveTypes: []string{"test"},
		},
	}

	err = cfg.Save()
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Verify file was created
	if _, err := os.Stat(ConfigPath()); os.IsNotExist(err) {
		t.Error("Config file was not created")
	}

	// Load and verify
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load after save failed: %v", err)
	}

	if loaded.Server.Port != 9999 {
		t.Errorf("Expected port 9999, got %d", loaded.Server.Port)
	}
}

func TestLoadInvalidTOML(t *testing.T) {
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origAppData := os.Getenv("APPDATA")

	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", tmpDir)
	} else {
		os.Setenv("XDG_CONFIG_HOME", tmpDir)
	}

	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
		}
	}()

	// Create invalid config file
	configDir := ConfigDir()
	os.MkdirAll(configDir, 0755)

	invalidContent := `this is not valid toml {{{{`
	if err := os.WriteFile(ConfigPath(), []byte(invalidContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	_, err = Load()
	if err == nil {
		t.Error("Expected error for invalid TOML")
	}
}

func TestDatabasePathNormalization(t *testing.T) {
	// Save original env vars
	origConfig := os.Getenv("XDG_CONFIG_HOME")
	origData := os.Getenv("XDG_DATA_HOME")
	origAppData := os.Getenv("APPDATA")
	origLocalAppData := os.Getenv("LOCALAPPDATA")

	tmpDir, err := os.MkdirTemp("", "config-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	if runtime.GOOS == "windows" {
		os.Setenv("APPDATA", filepath.Join(tmpDir, "appdata"))
		os.Setenv("LOCALAPPDATA", filepath.Join(tmpDir, "localappdata"))
	} else {
		os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmpDir, "config"))
		os.Setenv("XDG_DATA_HOME", filepath.Join(tmpDir, "data"))
	}

	defer func() {
		if runtime.GOOS == "windows" {
			os.Setenv("APPDATA", origAppData)
			os.Setenv("LOCALAPPDATA", origLocalAppData)
		} else {
			os.Setenv("XDG_CONFIG_HOME", origConfig)
			os.Setenv("XDG_DATA_HOME", origData)
		}
	}()

	// Create config with relative database path
	configDir := ConfigDir()
	os.MkdirAll(configDir, 0755)

	configContent := `[storage]
database_path = "custom.db"
`
	if err := os.WriteFile(ConfigPath(), []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	// Path should be made absolute
	if !filepath.IsAbs(cfg.Storage.DatabasePath) {
		t.Errorf("Expected absolute path, got %s", cfg.Storage.DatabasePath)
	}
}
