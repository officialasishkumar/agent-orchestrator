// Shared types used across the web app. Kept in a single file so every
// component can import from one place.

export type RepoConfig = {
  key: string;
  path: string;
  pre_start_script?: string;
  run_script?: string;
  readiness_check?: string;
  github_owner?: string;
  github_name?: string;
  github_url?: string;
};

export type RepoWorktree = {
  repo_key: string;
  source_repo_path: string;
  worktree_path: string;
  branch_name: string;
};

export type FeatureRecord = {
  feature_name: string;
  created_at: string;
  root_tmp_path: string;
  tmux_session_name?: string;
  session_provider?: string;
  session_launch_cmd?: string;
  claude_launch_cmd?: string;
  tmux_session_ready?: boolean;
  repos: RepoWorktree[];
};

export type InspectInfo = {
  feature_name: string;
  tmux_session: string;
  attach_command: string;
  root_tmp_path: string;
};

export type DirectoryEntry = {
  name: string;
  path: string;
};

export type DirectoryListing = {
  path: string;
  parent_path: string | null;
  home_path: string;
  entries: DirectoryEntry[];
};

export type GitHubUser = {
  login: string;
  name?: string;
  avatar_url?: string;
};

export type GitHubOrg = {
  login: string;
  avatar_url?: string;
};

export type GitHubStatus = {
  installed: boolean;
  authenticated: boolean;
  user?: GitHubUser;
  orgs?: GitHubOrg[];
  message?: string;
  clone_root: string;
};

export type GitHubRepoView = {
  name_with_owner: string;
  owner: string;
  name: string;
  description?: string;
  private: boolean;
  fork: boolean;
  archived: boolean;
  language?: string;
  stars: number;
  updated_at: string;
  pushed_at: string;
  default_branch?: string;
  html_url: string;
  ssh_url?: string;
  clone_url?: string;
  owner_avatar?: string;
  already_imported?: boolean;
  registry_key?: string;
  local_path?: string;
};

export type OwnerFilter = "all" | "mine" | string;

export type ImportDraft = {
  repo: GitHubRepoView;
  key: string;
  pre_start_script: string;
  run_script: string;
  readiness_check: string;
};

export type ToastKind = "info" | "success" | "error";

export type Toast = {
  id: string;
  kind: ToastKind;
  title: string;
  description?: string;
};
