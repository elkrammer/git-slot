package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type RepoInfo struct {
	Root       string // absolute path to project/ (the directory containing .git/)
	GitDir     string // absolute path to .git/
	IsBare     bool
	CurrentDir string // absolute path to cwd
}

type worktreeInfo struct {
	path      string
	branch    string
	isBare    bool
	isCurrent bool
	status    string
}

// walks up from cwd looking for a bare repo directory
func ResolveRepo() (*RepoInfo, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	dir := cwd
	for {
		gitDot := filepath.Join(dir, ".git")
		info, err := os.Stat(gitDot)
		if err == nil {
			if info.IsDir() {
				// found .git/ directory, check if bare
				if isBareRepo(gitDot) {
					return &RepoInfo{
						Root:       dir,
						GitDir:     gitDot,
						IsBare:     true,
						CurrentDir: cwd,
					}, nil
				}
				// .git/ exists but it's not bare  it's a regular repo, does not have our layout
			} else {
				// .git is a file - worktree gitdir link
				bareDir, err := readWorktreeGitdir(gitDot)
				if err == nil {
					root := filepath.Dir(bareDir)
					return &RepoInfo{
						Root:       root,
						GitDir:     bareDir,
						IsBare:     true,
						CurrentDir: cwd,
					}, nil
				}
			}
		}

		// scan for bare repo directories
		entries, err := os.ReadDir(dir)
		if err == nil {
			// the bare repo in a git-slot layout is always <name>.git/, so only directories with that suffix are worth probing
			var bareCandidates []string
			for _, entry := range entries {
				if !entry.IsDir() || !strings.HasSuffix(entry.Name(), ".git") {
					continue
				}
				candidate := filepath.Join(dir, entry.Name())
				if isBareRepo(candidate) {
					bareCandidates = append(bareCandidates, candidate)
				}
			}

			switch len(bareCandidates) {
			case 1:
				return &RepoInfo{
					Root:       dir,
					GitDir:     bareCandidates[0],
					IsBare:     true,
					CurrentDir: cwd,
				}, nil
			case 0:
				// keep walking up
			default:
				return nil, fmt.Errorf("multiple bare repos found in %s: %v", dir, bareCandidates)
			}
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return nil, fmt.Errorf("not in a git-slot repository (no bare repo found)")
}

func flattenBranch(branch string) string {
	return strings.ReplaceAll(branch, "/", "-")
}

func (r *RepoInfo) WorktreePath(branch string) string {
	return filepath.Join(r.Root, flattenBranch(branch))
}

// isBareRepo reports whether gitDir (a directory containing a config file)
// is a bare repository. Every non-zero git exit means "not bare", never a
// fatal error: exit 1 is a missing config file or an unset core.bare, while
// exit 128 is a config file that is not git config at all
// probing a candidate must never abort the upward walk.
func isBareRepo(gitDir string) bool {
	configPath := filepath.Join(gitDir, "config")
	out, err := exec.Command("git", "config", "--file", configPath, "--get", "core.bare").CombinedOutput()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "true"
}

func readWorktreeGitdir(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.SplitSeq(string(data), "\n")
	for line := range lines {
		line = strings.TrimSpace(line)
		if after, ok := strings.CutPrefix(line, "gitdir: "); ok {
			dir := after
			// bare repo is two levels up
			bareDir := filepath.Dir(filepath.Dir(dir))
			return bareDir, nil
		}
	}
	return "", fmt.Errorf("no gitdir line found in %s", path)
}
