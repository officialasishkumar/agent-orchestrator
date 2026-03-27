package gitops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func EnsureGitRepo(repoPath string) error {
	if _, err := os.Stat(repoPath); err != nil {
		return fmt.Errorf("repo path %q is not accessible: %w", repoPath, err)
	}
	_, err := runGit(repoPath, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		return fmt.Errorf("%q is not a git repository: %w", repoPath, err)
	}
	return nil
}

func BranchExists(repoPath, branchName string) (bool, error) {
	cmd := exec.Command("git", "-C", repoPath, "show-ref", "--verify", "--quiet", "refs/heads/"+branchName)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("checking branch %q failed: %w", branchName, err)
}

func CreateBranch(repoPath, branchName string) error {
	_, err := runGit(repoPath, "branch", branchName)
	if err != nil {
		return fmt.Errorf("create branch %q failed: %w", branchName, err)
	}
	return nil
}

func CreateBranchFromOriginMain(repoPath, branchName string) error {
	if _, err := runGit(repoPath, "fetch", "origin", "main"); err != nil {
		return fmt.Errorf("fetch origin/main failed: %w", err)
	}
	_, err := runGit(repoPath, "branch", branchName, "origin/main")
	if err != nil {
		return fmt.Errorf("create branch %q from origin/main failed: %w", branchName, err)
	}
	return nil
}

func DeleteBranch(repoPath, branchName string) error {
	_, err := runGit(repoPath, "branch", "-D", branchName)
	if err != nil {
		return fmt.Errorf("delete branch %q failed: %w", branchName, err)
	}
	return nil
}

func AddWorktree(repoPath, worktreePath, branchName string) error {
	if err := os.MkdirAll(filepath.Dir(worktreePath), 0o755); err != nil {
		return fmt.Errorf("create worktree parent dir failed: %w", err)
	}
	_, err := runGit(repoPath, "worktree", "add", worktreePath, branchName)
	if err != nil {
		return fmt.Errorf("create worktree %q failed: %w", worktreePath, err)
	}
	return nil
}

func RemoveWorktree(repoPath, worktreePath string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, worktreePath)

	_, err := runGit(repoPath, args...)
	if err != nil {
		return fmt.Errorf("remove worktree %q failed: %w", worktreePath, err)
	}
	return nil
}

func runGit(repoPath string, args ...string) (string, error) {
	gitArgs := append([]string{"-C", repoPath}, args...)
	cmd := exec.Command("git", gitArgs...)
	output, err := cmd.CombinedOutput()
	out := strings.TrimSpace(string(output))
	if err != nil {
		if out == "" {
			return "", err
		}
		return "", fmt.Errorf("%w: %s", err, out)
	}
	return out, nil
}
