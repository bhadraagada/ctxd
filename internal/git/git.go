// Package git provides git repository detection and parsing.
package git

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// RepoInfo contains information about a git repository.
type RepoInfo struct {
	// Root is the root directory of the repository
	Root string

	// Remote is the primary remote URL (usually "origin")
	Remote string

	// Branch is the current branch name
	Branch string

	// IsRepo indicates if this is a valid git repository
	IsRepo bool
}

// Detect detects git repository information from the given directory.
func Detect(dir string) (*RepoInfo, error) {
	info := &RepoInfo{}

	// Find the git root
	root, err := findGitRoot(dir)
	if err != nil {
		return info, nil // Not a git repo, but not an error
	}

	info.Root = root
	info.IsRepo = true

	// Get the remote URL
	info.Remote = getRemote(root)

	// Get the current branch
	info.Branch = getBranch(root)

	return info, nil
}

// findGitRoot finds the root of the git repository.
func findGitRoot(dir string) (string, error) {
	// Try using git command first
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}

	// Fallback: walk up looking for .git directory
	current := dir
	for {
		gitDir := filepath.Join(current, ".git")
		if info, err := os.Stat(gitDir); err == nil && info.IsDir() {
			return current, nil
		}

		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("not a git repository")
		}
		current = parent
	}
}

// getRemote gets the origin remote URL.
func getRemote(root string) string {
	// Try git command
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = root
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output))
	}

	// Fallback: read .git/config
	configPath := filepath.Join(root, ".git", "config")
	return parseRemoteFromConfig(configPath)
}

// parseRemoteFromConfig parses the remote URL from .git/config.
func parseRemoteFromConfig(configPath string) string {
	file, err := os.Open(configPath)
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	inOrigin := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == `[remote "origin"]` {
			inOrigin = true
			continue
		}

		if inOrigin {
			if strings.HasPrefix(line, "[") {
				break // New section
			}
			if strings.HasPrefix(line, "url = ") {
				return strings.TrimPrefix(line, "url = ")
			}
		}
	}

	return ""
}

// getBranch gets the current branch name.
func getBranch(root string) string {
	// Try git command
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = root
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output))
	}

	// Fallback: read .git/HEAD
	headPath := filepath.Join(root, ".git", "HEAD")
	data, err := os.ReadFile(headPath)
	if err != nil {
		return ""
	}

	head := strings.TrimSpace(string(data))
	if strings.HasPrefix(head, "ref: refs/heads/") {
		return strings.TrimPrefix(head, "ref: refs/heads/")
	}

	return ""
}

// NormalizeRemote normalizes a git remote URL for consistent comparison.
func NormalizeRemote(remote string) string {
	// Remove protocol
	remote = strings.TrimPrefix(remote, "https://")
	remote = strings.TrimPrefix(remote, "http://")
	remote = strings.TrimPrefix(remote, "git@")
	remote = strings.TrimPrefix(remote, "ssh://")
	remote = strings.TrimPrefix(remote, "git://")

	// Handle SSH URL format (git@github.com:user/repo.git)
	if idx := strings.Index(remote, ":"); idx > 0 && !strings.Contains(remote[:idx], "/") {
		remote = remote[:idx] + "/" + remote[idx+1:]
	}

	// Remove .git suffix
	remote = strings.TrimSuffix(remote, ".git")

	// Remove trailing slashes
	remote = strings.TrimSuffix(remote, "/")

	// Lowercase
	remote = strings.ToLower(remote)

	return remote
}

// ExtractRepoName extracts the repository name from a remote URL.
func ExtractRepoName(remote string) string {
	normalized := NormalizeRemote(remote)
	parts := strings.Split(normalized, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return normalized
}

// ExtractOwner extracts the owner/org from a remote URL.
func ExtractOwner(remote string) string {
	normalized := NormalizeRemote(remote)
	parts := strings.Split(normalized, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-2]
	}
	return ""
}
