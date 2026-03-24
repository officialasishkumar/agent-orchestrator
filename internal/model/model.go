package model

import "time"

type RepoWorktree struct {
	RepoKey        string `json:"repo_key"`
	SourceRepoPath string `json:"source_repo_path"`
	WorktreePath   string `json:"worktree_path"`
	BranchName     string `json:"branch_name"`
}

type FeatureRecord struct {
	FeatureName      string         `json:"feature_name"`
	CreatedAt        time.Time      `json:"created_at"`
	RootTmpPath      string         `json:"root_tmp_path"`
	TmuxSessionName  string         `json:"tmux_session_name,omitempty"`
	ClaudeLaunchCmd  string         `json:"claude_launch_cmd,omitempty"`
	TmuxSessionReady bool           `json:"tmux_session_ready,omitempty"`
	Repos            []RepoWorktree `json:"repos"`
}

type Registry struct {
	Features []FeatureRecord `json:"features"`
}
