package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeRemote(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		// HTTPS URLs
		{"https://github.com/user/repo.git", "github.com/user/repo"},
		{"https://github.com/user/repo", "github.com/user/repo"},
		{"http://github.com/user/repo.git", "github.com/user/repo"},

		// SSH URLs
		{"git@github.com:user/repo.git", "github.com/user/repo"},
		{"git@github.com:user/repo", "github.com/user/repo"},
		{"ssh://git@github.com/user/repo.git", "git@github.com/user/repo"}, // ssh:// prefix removed but git@ remains

		// Git protocol
		{"git://github.com/user/repo.git", "github.com/user/repo"},

		// Case normalization
		{"https://GitHub.com/User/Repo.git", "github.com/user/repo"},

		// Trailing slashes
		{"https://github.com/user/repo/", "github.com/user/repo"},

		// GitLab and other hosts
		{"https://gitlab.com/group/project.git", "gitlab.com/group/project"},
		{"git@gitlab.com:group/project.git", "gitlab.com/group/project"},

		// Nested groups
		{"https://gitlab.com/group/subgroup/project.git", "gitlab.com/group/subgroup/project"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := NormalizeRemote(tt.input)
			if result != tt.expected {
				t.Errorf("NormalizeRemote(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestExtractRepoName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://github.com/user/repo.git", "repo"},
		{"git@github.com:user/repo.git", "repo"},
		{"https://gitlab.com/group/subgroup/project.git", "project"},
		{"repo", "repo"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ExtractRepoName(tt.input)
			if result != tt.expected {
				t.Errorf("ExtractRepoName(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestExtractOwner(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://github.com/user/repo.git", "user"},
		{"git@github.com:org/repo.git", "org"},
		{"https://gitlab.com/group/subgroup/project.git", "subgroup"},
		{"repo", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ExtractOwner(tt.input)
			if result != tt.expected {
				t.Errorf("ExtractOwner(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestDetectNotARepo(t *testing.T) {
	// Create a temporary directory that's not a git repo
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	info, err := Detect(tmpDir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	if info.IsRepo {
		t.Error("Expected IsRepo to be false")
	}

	if info.Root != "" {
		t.Errorf("Expected empty Root, got %s", info.Root)
	}
}

func TestDetectWithGitDir(t *testing.T) {
	// Create a temporary directory with a .git folder
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create .git directory
	gitDir := filepath.Join(tmpDir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatalf("Failed to create .git dir: %v", err)
	}

	// Create HEAD file
	headContent := "ref: refs/heads/main\n"
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte(headContent), 0644); err != nil {
		t.Fatalf("Failed to create HEAD: %v", err)
	}

	// Create config file
	configContent := `[core]
	repositoryformatversion = 0
	filemode = true
[remote "origin"]
	url = https://github.com/test/repo.git
	fetch = +refs/heads/*:refs/remotes/origin/*
`
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config: %v", err)
	}

	info, err := Detect(tmpDir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	if !info.IsRepo {
		t.Error("Expected IsRepo to be true")
	}

	// The root should be the temp directory
	if info.Root != tmpDir {
		t.Errorf("Expected Root %s, got %s", tmpDir, info.Root)
	}
}

func TestParseRemoteFromConfig(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configContent := `[core]
	repositoryformatversion = 0
[remote "origin"]
	url = https://github.com/test/repo.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[branch "main"]
	remote = origin
`
	configPath := filepath.Join(tmpDir, "config")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config: %v", err)
	}

	remote := parseRemoteFromConfig(configPath)

	if remote != "https://github.com/test/repo.git" {
		t.Errorf("Expected remote URL, got %s", remote)
	}
}

func TestParseRemoteFromConfigNoOrigin(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	configContent := `[core]
	repositoryformatversion = 0
`
	configPath := filepath.Join(tmpDir, "config")
	if err := os.WriteFile(configPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("Failed to create config: %v", err)
	}

	remote := parseRemoteFromConfig(configPath)

	if remote != "" {
		t.Errorf("Expected empty remote, got %s", remote)
	}
}

func TestParseRemoteFromConfigNonexistent(t *testing.T) {
	remote := parseRemoteFromConfig("/nonexistent/path/config")

	if remote != "" {
		t.Errorf("Expected empty remote for nonexistent file, got %s", remote)
	}
}

func TestDetectFromSubdirectory(t *testing.T) {
	// Create a temporary directory structure
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create .git directory
	gitDir := filepath.Join(tmpDir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatalf("Failed to create .git dir: %v", err)
	}

	// Create HEAD file
	headContent := "ref: refs/heads/main\n"
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte(headContent), 0644); err != nil {
		t.Fatalf("Failed to create HEAD: %v", err)
	}

	// Create subdirectory
	subDir := filepath.Join(tmpDir, "src", "components")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("Failed to create subdirectory: %v", err)
	}

	info, err := Detect(subDir)
	if err != nil {
		t.Fatalf("Detect failed: %v", err)
	}

	if !info.IsRepo {
		t.Error("Expected IsRepo to be true when detecting from subdirectory")
	}

	if info.Root != tmpDir {
		t.Errorf("Expected Root %s, got %s", tmpDir, info.Root)
	}
}

func TestRepoInfo(t *testing.T) {
	info := RepoInfo{
		Root:   "/path/to/repo",
		Remote: "https://github.com/user/repo.git",
		Branch: "main",
		IsRepo: true,
	}

	if info.Root != "/path/to/repo" {
		t.Error("RepoInfo Root not set correctly")
	}

	if info.Remote != "https://github.com/user/repo.git" {
		t.Error("RepoInfo Remote not set correctly")
	}

	if info.Branch != "main" {
		t.Error("RepoInfo Branch not set correctly")
	}

	if !info.IsRepo {
		t.Error("RepoInfo IsRepo should be true")
	}
}

func TestGetBranchFromHEAD(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "git-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create .git directory
	gitDir := filepath.Join(tmpDir, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		t.Fatalf("Failed to create .git dir: %v", err)
	}

	tests := []struct {
		name     string
		head     string
		expected string
	}{
		{"main branch", "ref: refs/heads/main\n", "main"},
		{"feature branch", "ref: refs/heads/feature/test\n", "feature/test"},
		{"detached HEAD", "a1b2c3d4e5f6", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte(tt.head), 0644); err != nil {
				t.Fatalf("Failed to write HEAD: %v", err)
			}

			branch := getBranch(tmpDir)
			if branch != tt.expected {
				t.Errorf("getBranch() = %q, want %q", branch, tt.expected)
			}
		})
	}
}
