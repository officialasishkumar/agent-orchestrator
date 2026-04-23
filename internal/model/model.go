package model

import "time"

type RepoWorktree struct {
	RepoKey        string `json:"repo_key"`
	SourceRepoPath string `json:"source_repo_path"`
	WorktreePath   string `json:"worktree_path"`
	BranchName     string `json:"branch_name"`
	RunLogPath     string `json:"run_log_path,omitempty"`
	RunPID         int    `json:"run_pid,omitempty"`
}

type FeatureRecord struct {
	FeatureName      string         `json:"feature_name"`
	CreatedAt        time.Time      `json:"created_at"`
	RootTmpPath      string         `json:"root_tmp_path"`
	TmuxSessionName  string         `json:"tmux_session_name,omitempty"`
	SessionProvider  string         `json:"session_provider,omitempty"`
	SessionLaunchCmd string         `json:"session_launch_cmd,omitempty"`
	ClaudeLaunchCmd  string         `json:"claude_launch_cmd,omitempty"`
	TmuxSessionReady bool           `json:"tmux_session_ready,omitempty"`
	Repos            []RepoWorktree `json:"repos"`
}

type RepoRecord struct {
	Key            string `json:"key"`
	Path           string `json:"path"`
	PreStartScript string `json:"pre_start_script,omitempty"`
	RunScript      string `json:"run_script,omitempty"`
	ReadinessCheck string `json:"readiness_check,omitempty"`
	GithubOwner    string `json:"github_owner,omitempty"`
	GithubName     string `json:"github_name,omitempty"`
	GithubURL      string `json:"github_url,omitempty"`
}

type Registry struct {
	Repos    []RepoRecord    `json:"repos"`
	Features []FeatureRecord `json:"features"`
}
