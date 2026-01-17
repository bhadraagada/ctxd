// Package config handles configuration management for ctxd.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/pelletier/go-toml/v2"
)

// Config holds all configuration for ctxd.
type Config struct {
	// Server configuration
	Server ServerConfig `toml:"server"`

	// Storage configuration
	Storage StorageConfig `toml:"storage"`

	// Security configuration
	Security SecurityConfig `toml:"security"`
}

// ServerConfig holds HTTP server settings.
type ServerConfig struct {
	// Port to listen on (default: 9851)
	Port int `toml:"port"`

	// Host to bind to (default: 127.0.0.1)
	Host string `toml:"host"`
}

// StorageConfig holds storage settings.
type StorageConfig struct {
	// Path to SQLite database (default: <data_dir>/ctxd.db)
	DatabasePath string `toml:"database_path"`

	// Enable hybrid mode with .ctxd/ files
	HybridMode bool `toml:"hybrid_mode"`
}

// SecurityConfig holds security settings.
type SecurityConfig struct {
	// Enable at-rest encryption
	EncryptionEnabled bool `toml:"encryption_enabled"`

	// Patterns to never store (e.g., ".env", "*.key")
	DenyPatterns []string `toml:"deny_patterns"`

	// Auto-approve certain memory types
	AutoApproveTypes []string `toml:"auto_approve_types"`
}

// Default returns a Config with sensible defaults.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			Port: 9851,
			Host: "127.0.0.1",
		},
		Storage: StorageConfig{
			DatabasePath: filepath.Join(DataDir(), "ctxd.db"),
			HybridMode:   true,
		},
		Security: SecurityConfig{
			EncryptionEnabled: false,
			DenyPatterns:      []string{".env", "*.key", "*.pem", "credentials.*"},
			AutoApproveTypes:  []string{},
		},
	}
}

// ConfigDir returns the configuration directory path.
// Linux/macOS: ~/.config/ctxd
// Windows: %APPDATA%\ctxd
func ConfigDir() string {
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Roaming")
		}
		return filepath.Join(appData, "ctxd")
	}

	// XDG Base Directory Specification
	xdgConfig := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfig == "" {
		home, _ := os.UserHomeDir()
		xdgConfig = filepath.Join(home, ".config")
	}
	return filepath.Join(xdgConfig, "ctxd")
}

// DataDir returns the data directory path.
// Linux/macOS: ~/.local/share/ctxd
// Windows: %LOCALAPPDATA%\ctxd
func DataDir() string {
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
		return filepath.Join(localAppData, "ctxd")
	}

	// XDG Base Directory Specification
	xdgData := os.Getenv("XDG_DATA_HOME")
	if xdgData == "" {
		home, _ := os.UserHomeDir()
		xdgData = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(xdgData, "ctxd")
}

// ConfigPath returns the path to the config file.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.toml")
}

// PidPath returns the path to the PID file.
func PidPath() string {
	return filepath.Join(DataDir(), "ctxd.pid")
}

// LogPath returns the path to the log file.
func LogPath() string {
	return filepath.Join(DataDir(), "ctxd.log")
}

// EnsureDirs creates the config and data directories if they don't exist.
func EnsureDirs() error {
	if err := os.MkdirAll(ConfigDir(), 0755); err != nil {
		return fmt.Errorf("failed to create config dir: %w", err)
	}
	if err := os.MkdirAll(DataDir(), 0755); err != nil {
		return fmt.Errorf("failed to create data dir: %w", err)
	}
	return nil
}

// Load reads the config file or returns defaults if it doesn't exist.
func Load() (*Config, error) {
	cfg := Default()

	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := toml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Ensure database path is absolute
	if cfg.Storage.DatabasePath == "" {
		cfg.Storage.DatabasePath = filepath.Join(DataDir(), "ctxd.db")
	} else if !filepath.IsAbs(cfg.Storage.DatabasePath) {
		cfg.Storage.DatabasePath = filepath.Join(DataDir(), cfg.Storage.DatabasePath)
	}

	return cfg, nil
}

// Save writes the config to the config file.
func (c *Config) Save() error {
	if err := EnsureDirs(); err != nil {
		return err
	}

	data, err := toml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(ConfigPath(), data, 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// Address returns the full address string for the HTTP server.
func (c *Config) Address() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// BaseURL returns the base URL for the API.
func (c *Config) BaseURL() string {
	return fmt.Sprintf("http://%s", c.Address())
}
