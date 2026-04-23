package service

import (
	"agent-orchestrator/internal/gitops"
	"agent-orchestrator/internal/model"
	"agent-orchestrator/internal/registry"
	"agent-orchestrator/internal/tmuxops"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	DefaultBranchPrefix     = "feature/"
	DefaultWorkspaceRootDir = "parallel-workspace"
	DefaultSessionProvider  = SessionProviderClaude
	DefaultClaudeCmd        = "claude"
	CodexBypassFlag         = "--dangerously-bypass-approvals-and-sandbox"
	DefaultCodexCmd         = "codex " + CodexBypassFlag
	DefaultTmuxSessionPrefx = "wtc"
	readinessAttempts       = 10
	readinessInterval       = 2 * time.Second
	scriptTimeout           = 90 * time.Second
	maxScriptOutputChars    = 600
	defaultRepoLogLines     = 200
	maxRepoLogLines         = 5000
	maxRepoLogChars         = 40000
	maxPastedImageBytes     = 20 * 1024 * 1024
	repoStopGracePeriod     = 8 * time.Second
	repoStopForceWait       = 2 * time.Second
)

const (
	SessionProviderClaude = "claude"
	SessionProviderCodex  = "codex"
	ClaudeCmdEnvVar       = "WORKTREE_CLI_CLAUDE_CMD"
	CodexCmdEnvVar        = "WORKTREE_CLI_CODEX_CMD"
	RegistryPathEnvVar    = "WORKTREE_CLI_REGISTRY"
	WorkspaceRootEnvVar   = "WORKTREE_CLI_WORKSPACE_ROOT"
)

var featureNameSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var repoKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type ManagerOptions struct {
	RegistryPath      string
	BranchPrefix      string
	WorkspaceRootDir  string
	ClaudeCommand     string
	CodexCommand      string
	TmuxSessionPrefix string
}

type Manager struct {
	store             *registry.Store
	branchPrefix      string
	workspaceRootDir  string
	claudeCommand     string
	codexCommand      string
	tmuxSessionPrefix string
}

type CreateFeatureInput struct {
	FeatureName     string   `json:"feature_name"`
	RepoKeys        []string `json:"repo_keys"`
	SessionProvider string   `json:"session_provider,omitempty"`
}

type AddRepoToFeatureInput struct {
	FeatureName string `json:"feature_name"`
	RepoKey     string `json:"repo_key"`
}

type RepoConfig struct {
	Key            string `json:"key"`
	Path           string `json:"path"`
	PreStartScript string `json:"pre_start_script,omitempty"`
	RunScript      string `json:"run_script,omitempty"`
	ReadinessCheck string `json:"readiness_check,omitempty"`
	GithubOwner    string `json:"github_owner,omitempty"`
	GithubName     string `json:"github_name,omitempty"`
	GithubURL      string `json:"github_url,omitempty"`
}

type CreateRepoInput struct {
	Key            string `json:"key"`
	Path           string `json:"path"`
	PreStartScript string `json:"pre_start_script,omitempty"`
	RunScript      string `json:"run_script,omitempty"`
	ReadinessCheck string `json:"readiness_check,omitempty"`
}

type StartRepoForFeatureInput struct {
	FeatureName string `json:"feature_name"`
	RepoKey     string `json:"repo_key"`
}

type StopRepoForFeatureInput struct {
	FeatureName string `json:"feature_name"`
	RepoKey     string `json:"repo_key"`
}

type RepoScriptStepStatus struct {
	ScriptPath string `json:"script_path,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
}

type StartRepoForFeatureResult struct {
	FeatureName    string               `json:"feature_name"`
	RepoKey        string               `json:"repo_key"`
	WorktreePath   string               `json:"worktree_path"`
	RunLogPath     string               `json:"run_log_path,omitempty"`
	PreStart       RepoScriptStepStatus `json:"pre_start"`
	RunScript      RepoScriptStepStatus `json:"run_script"`
	ReadinessCheck RepoScriptStepStatus `json:"readiness_check"`
	Running        bool                 `json:"running"`
}

type RepoRunLogsInput struct {
	FeatureName string `json:"feature_name"`
	RepoKey     string `json:"repo_key"`
	Lines       int    `json:"lines,omitempty"`
}

type RepoRunLogsResult struct {
	FeatureName string    `json:"feature_name"`
	RepoKey     string    `json:"repo_key"`
	LogPath     string    `json:"log_path"`
	Content     string    `json:"content"`
	Lines       int       `json:"lines"`
	UpdatedAt   time.Time `json:"updated_at"`
	Truncated   bool      `json:"truncated"`
}

type InspectInfo struct {
	FeatureName   string `json:"feature_name"`
	TmuxSession   string `json:"tmux_session"`
	AttachCommand string `json:"attach_command"`
	RootTmpPath   string `json:"root_tmp_path"`
}

type createdBranch struct {
	repoPath   string
	branchName string
}

func NewManager(opts ManagerOptions) (*Manager, error) {
	storePath := strings.TrimSpace(opts.RegistryPath)
	if storePath == "" {
		storePath = strings.TrimSpace(os.Getenv(RegistryPathEnvVar))
	}
	if storePath == "" {
		defaultPath, err := registry.DefaultPath()
		if err != nil {
			return nil, fmt.Errorf("resolve default registry path failed: %w", err)
		}
		storePath = defaultPath
	}

	branchPrefix := strings.TrimSpace(opts.BranchPrefix)
	if branchPrefix == "" {
		branchPrefix = DefaultBranchPrefix
	}

	workspaceRootDir := strings.TrimSpace(opts.WorkspaceRootDir)
	if workspaceRootDir == "" {
		workspaceRootDir = strings.TrimSpace(os.Getenv(WorkspaceRootEnvVar))
	}
	if workspaceRootDir == "" {
		if home, herr := os.UserHomeDir(); herr == nil && home != "" {
			workspaceRootDir = filepath.Join(home, DefaultWorkspaceRootDir)
		} else {
			workspaceRootDir = filepath.Join(os.TempDir(), DefaultWorkspaceRootDir)
		}
	}

	claudeCommand := strings.TrimSpace(opts.ClaudeCommand)
	if claudeCommand == "" {
		claudeCommand = strings.TrimSpace(os.Getenv(ClaudeCmdEnvVar))
	}
	if claudeCommand == "" {
		claudeCommand = DefaultClaudeCmd
	}

	codexCommand := strings.TrimSpace(opts.CodexCommand)
	if codexCommand == "" {
		codexCommand = strings.TrimSpace(os.Getenv(CodexCmdEnvVar))
	}
	if codexCommand == "" {
		codexCommand = DefaultCodexCmd
	}
	codexCommand = EnsureCodexBypassFlag(codexCommand)

	tmuxSessionPrefix := strings.TrimSpace(opts.TmuxSessionPrefix)
	if tmuxSessionPrefix == "" {
		tmuxSessionPrefix = DefaultTmuxSessionPrefx
	}

	return &Manager{
		store:             registry.NewStore(storePath),
		branchPrefix:      branchPrefix,
		workspaceRootDir:  workspaceRootDir,
		claudeCommand:     claudeCommand,
		codexCommand:      codexCommand,
		tmuxSessionPrefix: tmuxSessionPrefix,
	}, nil
}

func (m *Manager) RegistryPath() string {
	return m.store.Path()
}

func (m *Manager) workspacePath(workspaceKey string) string {
	if filepath.IsAbs(m.workspaceRootDir) {
		return filepath.Join(m.workspaceRootDir, workspaceKey)
	}
	return filepath.Join(os.TempDir(), m.workspaceRootDir, workspaceKey)
}

func (m *Manager) ClaudeCommand() string {
	return m.claudeCommand
}

func (m *Manager) CodexCommand() string {
	return m.codexCommand
}

func (m *Manager) LaunchCommandForProvider(provider string) (string, error) {
	normalized, err := NormalizeSessionProvider(provider)
	if err != nil {
		return "", err
	}
	switch normalized {
	case SessionProviderClaude:
		return m.claudeCommand, nil
	case SessionProviderCodex:
		return EnsureCodexBypassFlag(m.codexCommand), nil
	default:
		return "", fmt.Errorf("unsupported session provider %q", normalized)
	}
}

func (m *Manager) LaunchCommandForFeature(provider, sessionLaunchCmd, claudeLaunchCmd string) (string, error) {
	normalized, err := NormalizeSessionProvider(provider)
	if err != nil {
		return "", err
	}

	launchCmd := strings.TrimSpace(sessionLaunchCmd)
	if launchCmd == "" {
		launchCmd = strings.TrimSpace(claudeLaunchCmd)
	}
	if launchCmd == "" {
		return m.LaunchCommandForProvider(normalized)
	}
	if normalized == SessionProviderCodex {
		return EnsureCodexBypassFlag(launchCmd), nil
	}
	return launchCmd, nil
}

func (m *Manager) AvailableRepos() (map[string]string, []string, error) {
	reg, err := m.store.Load()
	if err != nil {
		return nil, nil, err
	}

	repoMap := make(map[string]string, len(reg.Repos))
	for _, repo := range reg.Repos {
		if _, exists := repoMap[repo.Key]; exists {
			return nil, nil, fmt.Errorf("duplicate repo key %q in registry", repo.Key)
		}
		repoMap[repo.Key] = repo.Path
	}

	repoKeys := make([]string, 0, len(repoMap))
	for key := range repoMap {
		repoKeys = append(repoKeys, key)
	}
	sort.Strings(repoKeys)
	return repoMap, repoKeys, nil
}

func (m *Manager) AvailableRepoConfigs() ([]RepoConfig, error) {
	reg, err := m.store.Load()
	if err != nil {
		return nil, err
	}

	entries := append([]model.RepoRecord(nil), reg.Repos...)
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Key < entries[j].Key
	})

	out := make([]RepoConfig, 0, len(entries))
	for _, repo := range entries {
		out = append(out, RepoConfig{
			Key:            repo.Key,
			Path:           repo.Path,
			PreStartScript: repo.PreStartScript,
			RunScript:      repo.RunScript,
			ReadinessCheck: repo.ReadinessCheck,
			GithubOwner:    repo.GithubOwner,
			GithubName:     repo.GithubName,
			GithubURL:      repo.GithubURL,
		})
	}
	return out, nil
}

func (m *Manager) CreateRepo(input CreateRepoInput) (RepoConfig, error) {
	key := strings.TrimSpace(input.Key)
	if key == "" {
		return RepoConfig{}, errors.New("repo key cannot be empty")
	}
	if !repoKeyPattern.MatchString(key) {
		return RepoConfig{}, errors.New("repo key can only contain letters, numbers, dot, underscore, and hyphen")
	}

	repoPath := strings.TrimSpace(input.Path)
	if repoPath == "" {
		return RepoConfig{}, errors.New("repo path cannot be empty")
	}
	repoPath = expandHome(repoPath)
	preStartScript := strings.TrimSpace(input.PreStartScript)
	runScript := strings.TrimSpace(input.RunScript)
	readinessCheck := strings.TrimSpace(input.ReadinessCheck)
	absPath, err := filepath.Abs(repoPath)
	if err != nil {
		return RepoConfig{}, fmt.Errorf("resolve repo path %q failed: %w", repoPath, err)
	}
	if err := gitops.EnsureGitRepo(absPath); err != nil {
		return RepoConfig{}, err
	}

	reg, err := m.store.Load()
	if err != nil {
		return RepoConfig{}, fmt.Errorf("load registry failed: %w", err)
	}
	if findRepoIndex(reg, key) >= 0 {
		return RepoConfig{}, fmt.Errorf("repo key %q already exists", key)
	}

	repo := model.RepoRecord{
		Key:            key,
		Path:           absPath,
		PreStartScript: preStartScript,
		RunScript:      runScript,
		ReadinessCheck: readinessCheck,
	}
	reg.Repos = append(reg.Repos, repo)
	sort.Slice(reg.Repos, func(i, j int) bool {
		return reg.Repos[i].Key < reg.Repos[j].Key
	})
	if err := m.store.Save(reg); err != nil {
		return RepoConfig{}, fmt.Errorf("save registry failed: %w", err)
	}
	return RepoConfig{
		Key:            repo.Key,
		Path:           repo.Path,
		PreStartScript: repo.PreStartScript,
		RunScript:      repo.RunScript,
		ReadinessCheck: repo.ReadinessCheck,
		GithubOwner:    repo.GithubOwner,
		GithubName:     repo.GithubName,
		GithubURL:      repo.GithubURL,
	}, nil
}

func (m *Manager) DeleteRepo(repoKey string) error {
	key := strings.TrimSpace(repoKey)
	if key == "" {
		return errors.New("repo key cannot be empty")
	}

	reg, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("load registry failed: %w", err)
	}
	idx := findRepoIndex(reg, key)
	if idx < 0 {
		return fmt.Errorf("repo key %q not found", key)
	}

	reg.Repos = append(reg.Repos[:idx], reg.Repos[idx+1:]...)
	if err := m.store.Save(reg); err != nil {
		return fmt.Errorf("save registry failed: %w", err)
	}
	return nil
}

func (m *Manager) ListFeatures() ([]model.FeatureRecord, error) {
	reg, err := m.store.Load()
	if err != nil {
		return nil, fmt.Errorf("load registry failed: %w", err)
	}

	features := append([]model.FeatureRecord(nil), reg.Features...)
	sort.Slice(features, func(i, j int) bool {
		return features[i].CreatedAt.Before(features[j].CreatedAt)
	})
	return features, nil
}

func (m *Manager) GetFeature(featureName string) (model.FeatureRecord, error) {
	reg, err := m.store.Load()
	if err != nil {
		return model.FeatureRecord{}, fmt.Errorf("load registry failed: %w", err)
	}
	idx := findFeatureIndex(reg, featureName)
	if idx < 0 {
		return model.FeatureRecord{}, fmt.Errorf("feature %q not found", featureName)
	}
	return reg.Features[idx], nil
}

func (m *Manager) CreateFeature(input CreateFeatureInput) (model.FeatureRecord, error) {
	if err := ValidateFeatureName(input.FeatureName); err != nil {
		return model.FeatureRecord{}, err
	}
	if len(input.RepoKeys) == 0 {
		return model.FeatureRecord{}, errors.New("at least one repository must be selected")
	}

	reg, err := m.store.Load()
	if err != nil {
		return model.FeatureRecord{}, fmt.Errorf("load registry failed: %w", err)
	}
	if findFeatureIndex(reg, input.FeatureName) >= 0 {
		return model.FeatureRecord{}, fmt.Errorf("feature %q already exists in registry", input.FeatureName)
	}

	repoMap, _, err := m.AvailableRepos()
	if err != nil {
		return model.FeatureRecord{}, err
	}

	workspaceKey := WorkspaceKeyFromFeature(input.FeatureName)
	rootTmpPath := m.workspacePath(workspaceKey)
	if _, statErr := os.Stat(rootTmpPath); statErr == nil {
		return model.FeatureRecord{}, fmt.Errorf("workspace path already exists: %s", rootTmpPath)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return model.FeatureRecord{}, fmt.Errorf("cannot inspect workspace path %s: %w", rootTmpPath, statErr)
	}

	branchName := m.branchNameFromFeature(input.FeatureName)
	sessionName := m.tmuxSessionNameFromFeature(input.FeatureName)
	sessionProvider, err := NormalizeSessionProvider(input.SessionProvider)
	if err != nil {
		return model.FeatureRecord{}, err
	}
	launchCmd, err := m.LaunchCommandForProvider(sessionProvider)
	if err != nil {
		return model.FeatureRecord{}, err
	}

	if err := tmuxops.EnsureTmux(); err != nil {
		return model.FeatureRecord{}, err
	}
	if err := tmuxops.ValidateShellCommand(launchCmd); err != nil {
		return model.FeatureRecord{}, err
	}
	sessionExists, err := tmuxops.SessionExists(sessionName)
	if err != nil {
		return model.FeatureRecord{}, err
	}
	if sessionExists {
		return model.FeatureRecord{}, fmt.Errorf("tmux session %q already exists", sessionName)
	}

	createdWorktrees := make([]model.RepoWorktree, 0, len(input.RepoKeys))
	createdBranches := make([]createdBranch, 0, len(input.RepoKeys))

	for _, repoKey := range input.RepoKeys {
		repoPath, ok := repoMap[repoKey]
		if !ok {
			rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, "")
			return model.FeatureRecord{}, withRollback(fmt.Errorf("unknown repo key %q", repoKey), rollbackWarnings)
		}

		if err := gitops.EnsureGitRepo(repoPath); err != nil {
			rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, "")
			return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
		}

		branchExists, err := gitops.BranchExists(repoPath, branchName)
		if err != nil {
			rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, "")
			return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
		}
		if !branchExists {
			if err := gitops.CreateBranchFromOriginMain(repoPath, branchName); err != nil {
				rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, "")
				return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
			}
			createdBranches = append(createdBranches, createdBranch{repoPath: repoPath, branchName: branchName})
		}

		worktreePath := filepath.Join(rootTmpPath, repoKey)
		if err := gitops.AddWorktree(repoPath, worktreePath, branchName); err != nil {
			rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, "")
			return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
		}

		createdWorktrees = append(createdWorktrees, model.RepoWorktree{
			RepoKey:        repoKey,
			SourceRepoPath: repoPath,
			WorktreePath:   worktreePath,
			BranchName:     branchName,
		})
	}

	if err := tmuxops.CreateSession(sessionName, rootTmpPath, launchCmd); err != nil {
		rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, sessionName)
		return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
	}

	record := model.FeatureRecord{
		FeatureName:      input.FeatureName,
		CreatedAt:        time.Now().UTC(),
		RootTmpPath:      rootTmpPath,
		TmuxSessionName:  sessionName,
		SessionProvider:  sessionProvider,
		SessionLaunchCmd: launchCmd,
		ClaudeLaunchCmd:  launchCmd,
		TmuxSessionReady: true,
		Repos:            createdWorktrees,
	}
	reg.Features = append(reg.Features, record)
	if err := m.store.Save(reg); err != nil {
		rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, sessionName)
		return model.FeatureRecord{}, withRollback(fmt.Errorf("save registry failed: %w", err), rollbackWarnings)
	}

	return record, nil
}

func (m *Manager) AddRepoToFeature(input AddRepoToFeatureInput) (model.FeatureRecord, error) {
	featureName := strings.TrimSpace(input.FeatureName)
	repoKey := strings.TrimSpace(input.RepoKey)
	if featureName == "" {
		return model.FeatureRecord{}, errors.New("feature name cannot be empty")
	}
	if repoKey == "" {
		return model.FeatureRecord{}, errors.New("repo key cannot be empty")
	}

	reg, err := m.store.Load()
	if err != nil {
		return model.FeatureRecord{}, fmt.Errorf("load registry failed: %w", err)
	}
	idx := findFeatureIndex(reg, featureName)
	if idx < 0 {
		return model.FeatureRecord{}, fmt.Errorf("feature %q not found", featureName)
	}

	feature := reg.Features[idx]
	for _, repo := range feature.Repos {
		if repo.RepoKey == repoKey {
			return model.FeatureRecord{}, fmt.Errorf("repo %q is already attached to feature %q", repoKey, featureName)
		}
	}

	repoMap, _, err := m.AvailableRepos()
	if err != nil {
		return model.FeatureRecord{}, err
	}
	repoPath, ok := repoMap[repoKey]
	if !ok {
		return model.FeatureRecord{}, fmt.Errorf("unknown repo key %q", repoKey)
	}

	if err := gitops.EnsureGitRepo(repoPath); err != nil {
		return model.FeatureRecord{}, err
	}

	if strings.TrimSpace(feature.RootTmpPath) == "" {
		return model.FeatureRecord{}, fmt.Errorf("feature %q has empty root tmp path", featureName)
	}
	if err := os.MkdirAll(feature.RootTmpPath, 0o755); err != nil {
		return model.FeatureRecord{}, fmt.Errorf("ensure feature root tmp path %q failed: %w", feature.RootTmpPath, err)
	}

	branchName := ""
	for _, repo := range feature.Repos {
		if strings.TrimSpace(repo.BranchName) != "" {
			branchName = repo.BranchName
			break
		}
	}
	if branchName == "" {
		branchName = m.branchNameFromFeature(feature.FeatureName)
	}

	branchCreated := false
	branchExists, err := gitops.BranchExists(repoPath, branchName)
	if err != nil {
		return model.FeatureRecord{}, err
	}
	if !branchExists {
		if err := gitops.CreateBranchFromOriginMain(repoPath, branchName); err != nil {
			return model.FeatureRecord{}, err
		}
		branchCreated = true
	}

	worktreePath := filepath.Join(feature.RootTmpPath, repoKey)
	if _, statErr := os.Stat(worktreePath); statErr == nil {
		rollbackWarnings := make([]string, 0)
		if branchCreated {
			if delErr := gitops.DeleteBranch(repoPath, branchName); delErr != nil {
				rollbackWarnings = append(rollbackWarnings, fmt.Sprintf("rollback delete branch %s (%s) failed: %v", branchName, repoPath, delErr))
			}
		}
		return model.FeatureRecord{}, withRollback(fmt.Errorf("worktree path already exists: %s", worktreePath), rollbackWarnings)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		rollbackWarnings := make([]string, 0)
		if branchCreated {
			if delErr := gitops.DeleteBranch(repoPath, branchName); delErr != nil {
				rollbackWarnings = append(rollbackWarnings, fmt.Sprintf("rollback delete branch %s (%s) failed: %v", branchName, repoPath, delErr))
			}
		}
		return model.FeatureRecord{}, withRollback(fmt.Errorf("cannot inspect worktree path %s: %w", worktreePath, statErr), rollbackWarnings)
	}

	if err := gitops.AddWorktree(repoPath, worktreePath, branchName); err != nil {
		rollbackWarnings := make([]string, 0)
		if branchCreated {
			if delErr := gitops.DeleteBranch(repoPath, branchName); delErr != nil {
				rollbackWarnings = append(rollbackWarnings, fmt.Sprintf("rollback delete branch %s (%s) failed: %v", branchName, repoPath, delErr))
			}
		}
		return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
	}

	feature.Repos = append(feature.Repos, model.RepoWorktree{
		RepoKey:        repoKey,
		SourceRepoPath: repoPath,
		WorktreePath:   worktreePath,
		BranchName:     branchName,
	})
	reg.Features[idx] = feature
	if err := m.store.Save(reg); err != nil {
		rollbackWarnings := make([]string, 0)
		if rmErr := gitops.RemoveWorktree(repoPath, worktreePath, true); rmErr != nil {
			rollbackWarnings = append(rollbackWarnings, fmt.Sprintf("rollback remove worktree %s failed: %v", worktreePath, rmErr))
		}
		if branchCreated {
			if delErr := gitops.DeleteBranch(repoPath, branchName); delErr != nil {
				rollbackWarnings = append(rollbackWarnings, fmt.Sprintf("rollback delete branch %s (%s) failed: %v", branchName, repoPath, delErr))
			}
		}
		return model.FeatureRecord{}, withRollback(fmt.Errorf("save registry failed: %w", err), rollbackWarnings)
	}

	return feature, nil
}

func (m *Manager) StartRepoForFeature(input StartRepoForFeatureInput) (StartRepoForFeatureResult, error) {
	featureName := strings.TrimSpace(input.FeatureName)
	repoKey := strings.TrimSpace(input.RepoKey)
	if featureName == "" {
		return StartRepoForFeatureResult{}, errors.New("feature name cannot be empty")
	}
	if repoKey == "" {
		return StartRepoForFeatureResult{}, errors.New("repo key cannot be empty")
	}

	reg, err := m.store.Load()
	if err != nil {
		return StartRepoForFeatureResult{}, fmt.Errorf("load registry failed: %w", err)
	}
	featureIdx := findFeatureIndex(reg, featureName)
	if featureIdx < 0 {
		return StartRepoForFeatureResult{}, fmt.Errorf("feature %q not found", featureName)
	}
	repoIdx := findRepoIndex(reg, repoKey)
	if repoIdx < 0 {
		return StartRepoForFeatureResult{}, fmt.Errorf("repo key %q not found", repoKey)
	}

	repoCfg := reg.Repos[repoIdx]
	feature := reg.Features[featureIdx]
	worktreePath := ""
	repoWorktreeIdx := -1
	for i, repo := range feature.Repos {
		if repo.RepoKey == repoKey {
			worktreePath = repo.WorktreePath
			repoWorktreeIdx = i
			break
		}
	}
	if worktreePath == "" {
		return StartRepoForFeatureResult{}, fmt.Errorf("repo %q is not attached to feature %q", repoKey, featureName)
	}
	if _, err := os.Stat(worktreePath); err != nil {
		return StartRepoForFeatureResult{}, fmt.Errorf("worktree path %q is not accessible: %w", worktreePath, err)
	}

	result := StartRepoForFeatureResult{
		FeatureName:  featureName,
		RepoKey:      repoKey,
		WorktreePath: worktreePath,
		RunLogPath:   strings.TrimSpace(feature.Repos[repoWorktreeIdx].RunLogPath),
		PreStart: RepoScriptStepStatus{
			ScriptPath: repoCfg.PreStartScript,
			Status:     "not_configured",
		},
		RunScript: RepoScriptStepStatus{
			ScriptPath: repoCfg.RunScript,
			Status:     "not_configured",
		},
		ReadinessCheck: RepoScriptStepStatus{
			ScriptPath: repoCfg.ReadinessCheck,
			Status:     "not_configured",
		},
		Running: false,
	}

	if strings.TrimSpace(repoCfg.PreStartScript) != "" {
		preOutput, preErr := runScriptOnce(repoCfg.PreStartScript, worktreePath, scriptTimeout)
		if preErr != nil {
			result.PreStart.Status = "failed"
			result.PreStart.Message = formatScriptMessage(fmt.Sprintf("pre-start failed: %v", preErr), preOutput)
			return result, nil
		}
		result.PreStart.Status = "passed"
		result.PreStart.Message = formatScriptMessage("pre-start passed", preOutput)
	}

	if strings.TrimSpace(repoCfg.RunScript) != "" {
		existingPID := feature.Repos[repoWorktreeIdx].RunPID
		if existingPID > 0 && isProcessRunning(existingPID) {
			result.RunScript.Status = "already_running"
			result.RunScript.Message = fmt.Sprintf("run script already running (pid %d)", existingPID)
			result.Running = true
			result.ReadinessCheck.Message = "skipped because run script is already running"
			return result, nil
		}

		logPath, runPID, runErr := startScriptDetached(repoCfg.RunScript, worktreePath, featureName, repoKey)
		if runErr != nil {
			result.RunScript.Status = "failed"
			result.RunScript.Message = runErr.Error()
			return result, nil
		}
		feature.Repos[repoWorktreeIdx].RunLogPath = logPath
		feature.Repos[repoWorktreeIdx].RunPID = runPID
		reg.Features[featureIdx] = feature
		if err := m.store.Save(reg); err != nil {
			result.RunScript.Status = "failed"
			result.RunScript.Message = fmt.Sprintf("run script started but failed to persist log path: %v", err)
			return result, nil
		}
		result.RunScript.Status = "started"
		result.RunScript.Message = fmt.Sprintf("run script started (pid: %d, logs: %s)", runPID, logPath)
		result.RunLogPath = logPath
	}

	if strings.TrimSpace(repoCfg.ReadinessCheck) == "" {
		result.Running = true
		result.ReadinessCheck.Message = "no readiness-check configured; marked running"
		return result, nil
	}

	var lastOutput string
	var lastCheckErr error
	for attempt := 1; attempt <= readinessAttempts; attempt++ {
		output, checkErr := runScriptOnce(repoCfg.ReadinessCheck, worktreePath, scriptTimeout)
		lastOutput = output
		lastCheckErr = checkErr
		if checkErr == nil {
			result.ReadinessCheck.Status = "passed"
			result.ReadinessCheck.Message = formatScriptMessage(
				fmt.Sprintf("readiness passed on attempt %d/%d", attempt, readinessAttempts),
				output,
			)
			result.Running = true
			return result, nil
		}
		if attempt < readinessAttempts {
			time.Sleep(readinessInterval)
		}
	}

	result.ReadinessCheck.Status = "failed"
	result.ReadinessCheck.Message = formatScriptMessage(
		fmt.Sprintf("readiness failed after %d attempts: %v", readinessAttempts, lastCheckErr),
		lastOutput,
	)
	result.Running = false
	return result, nil
}

func (m *Manager) StopRepoForFeature(input StopRepoForFeatureInput) (StartRepoForFeatureResult, error) {
	featureName := strings.TrimSpace(input.FeatureName)
	repoKey := strings.TrimSpace(input.RepoKey)
	if featureName == "" {
		return StartRepoForFeatureResult{}, errors.New("feature name cannot be empty")
	}
	if repoKey == "" {
		return StartRepoForFeatureResult{}, errors.New("repo key cannot be empty")
	}

	reg, err := m.store.Load()
	if err != nil {
		return StartRepoForFeatureResult{}, fmt.Errorf("load registry failed: %w", err)
	}
	featureIdx := findFeatureIndex(reg, featureName)
	if featureIdx < 0 {
		return StartRepoForFeatureResult{}, fmt.Errorf("feature %q not found", featureName)
	}
	repoIdx := findRepoIndex(reg, repoKey)
	if repoIdx < 0 {
		return StartRepoForFeatureResult{}, fmt.Errorf("repo key %q not found", repoKey)
	}

	repoCfg := reg.Repos[repoIdx]
	feature := reg.Features[featureIdx]
	worktreePath := ""
	repoWorktreeIdx := -1
	for i, repo := range feature.Repos {
		if repo.RepoKey == repoKey {
			worktreePath = repo.WorktreePath
			repoWorktreeIdx = i
			break
		}
	}
	if worktreePath == "" {
		return StartRepoForFeatureResult{}, fmt.Errorf("repo %q is not attached to feature %q", repoKey, featureName)
	}

	result := StartRepoForFeatureResult{
		FeatureName:  featureName,
		RepoKey:      repoKey,
		WorktreePath: worktreePath,
		RunLogPath:   strings.TrimSpace(feature.Repos[repoWorktreeIdx].RunLogPath),
		PreStart: RepoScriptStepStatus{
			ScriptPath: repoCfg.PreStartScript,
			Status:     "not_configured",
		},
		RunScript: RepoScriptStepStatus{
			ScriptPath: repoCfg.RunScript,
			Status:     "not_configured",
		},
		ReadinessCheck: RepoScriptStepStatus{
			ScriptPath: repoCfg.ReadinessCheck,
			Status:     "not_configured",
		},
		Running: false,
	}

	if strings.TrimSpace(repoCfg.RunScript) == "" {
		result.RunScript.Message = "no run script configured for repo"
		result.ReadinessCheck.Message = "repo is not running"
		return result, nil
	}

	runPID := feature.Repos[repoWorktreeIdx].RunPID
	if runPID <= 0 || !isProcessRunning(runPID) {
		feature.Repos[repoWorktreeIdx].RunPID = 0
		reg.Features[featureIdx] = feature
		if err := m.store.Save(reg); err != nil {
			result.RunScript.Status = "failed"
			result.RunScript.Message = fmt.Sprintf("repo is not running, but failed to persist state: %v", err)
			return result, nil
		}
		result.RunScript.Status = "not_running"
		result.RunScript.Message = "run script is not currently running"
		result.ReadinessCheck.Message = "repo is not running"
		return result, nil
	}

	stopMessage, stopErr := stopProcessGracefully(runPID, repoStopGracePeriod, repoStopForceWait)
	if stopErr != nil {
		result.RunScript.Status = "failed"
		result.RunScript.Message = stopErr.Error()
		return result, nil
	}

	feature.Repos[repoWorktreeIdx].RunPID = 0
	reg.Features[featureIdx] = feature
	if err := m.store.Save(reg); err != nil {
		result.RunScript.Status = "failed"
		result.RunScript.Message = fmt.Sprintf("process stopped, but failed to persist state: %v", err)
		return result, nil
	}

	result.RunScript.Status = "stopped"
	result.RunScript.Message = stopMessage
	result.ReadinessCheck.Message = "repo is not running"
	return result, nil
}

func (m *Manager) RepoRunLogs(input RepoRunLogsInput) (RepoRunLogsResult, error) {
	featureName := strings.TrimSpace(input.FeatureName)
	repoKey := strings.TrimSpace(input.RepoKey)
	if featureName == "" {
		return RepoRunLogsResult{}, errors.New("feature name cannot be empty")
	}
	if repoKey == "" {
		return RepoRunLogsResult{}, errors.New("repo key cannot be empty")
	}

	lines := input.Lines
	if lines <= 0 {
		lines = defaultRepoLogLines
	}
	if lines > maxRepoLogLines {
		lines = maxRepoLogLines
	}

	reg, err := m.store.Load()
	if err != nil {
		return RepoRunLogsResult{}, fmt.Errorf("load registry failed: %w", err)
	}
	featureIdx := findFeatureIndex(reg, featureName)
	if featureIdx < 0 {
		return RepoRunLogsResult{}, fmt.Errorf("feature %q not found", featureName)
	}

	feature := reg.Features[featureIdx]
	repoWorktreeIdx := -1
	for i, repo := range feature.Repos {
		if repo.RepoKey == repoKey {
			repoWorktreeIdx = i
			break
		}
	}
	if repoWorktreeIdx < 0 {
		return RepoRunLogsResult{}, fmt.Errorf("repo %q is not attached to feature %q", repoKey, featureName)
	}

	preferredPath := strings.TrimSpace(feature.Repos[repoWorktreeIdx].RunLogPath)
	logPath, err := resolveRepoRunLogPath(featureName, repoKey, preferredPath)
	if err != nil {
		return RepoRunLogsResult{}, err
	}

	contentBytes, err := os.ReadFile(logPath)
	if err != nil {
		return RepoRunLogsResult{}, fmt.Errorf("read log file %q failed: %w", logPath, err)
	}
	content, truncated := tailLogContent(string(contentBytes), lines, maxRepoLogChars)

	info, err := os.Stat(logPath)
	if err != nil {
		return RepoRunLogsResult{}, fmt.Errorf("inspect log file %q failed: %w", logPath, err)
	}

	return RepoRunLogsResult{
		FeatureName: featureName,
		RepoKey:     repoKey,
		LogPath:     logPath,
		Content:     content,
		Lines:       lines,
		UpdatedAt:   info.ModTime().UTC(),
		Truncated:   truncated,
	}, nil
}

func (m *Manager) SavePastedImage(featureName string, fileName string, mimeType string, dataBase64 string) (string, error) {
	name := strings.TrimSpace(featureName)
	if name == "" {
		return "", errors.New("feature name cannot be empty")
	}
	payload := strings.TrimSpace(dataBase64)
	if payload == "" {
		return "", errors.New("image payload cannot be empty")
	}
	if comma := strings.Index(payload, ","); comma >= 0 && strings.Contains(payload[:comma], ";base64") {
		payload = payload[comma+1:]
	}

	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(payload)
		if err != nil {
			return "", fmt.Errorf("decode image payload failed: %w", err)
		}
	}
	if len(raw) == 0 {
		return "", errors.New("decoded image payload is empty")
	}
	if len(raw) > maxPastedImageBytes {
		return "", fmt.Errorf("image payload exceeds %d bytes", maxPastedImageBytes)
	}

	reg, err := m.store.Load()
	if err != nil {
		return "", fmt.Errorf("load registry failed: %w", err)
	}
	featureIdx := findFeatureIndex(reg, name)
	if featureIdx < 0 {
		return "", fmt.Errorf("feature %q not found", name)
	}

	rootPath := strings.TrimSpace(reg.Features[featureIdx].RootTmpPath)
	if rootPath == "" {
		return "", fmt.Errorf("feature %q has empty root tmp path", name)
	}
	if err := os.MkdirAll(rootPath, 0o755); err != nil {
		return "", fmt.Errorf("ensure feature root path %q failed: %w", rootPath, err)
	}

	ext := inferImageExtension(fileName, mimeType)
	targetPath := filepath.Join(rootPath, fmt.Sprintf("pasted-%d%s", time.Now().UnixNano(), ext))
	if err := os.WriteFile(targetPath, raw, 0o644); err != nil {
		return "", fmt.Errorf("write pasted image failed: %w", err)
	}
	return targetPath, nil
}

func (m *Manager) DeleteFeature(featureName string, force bool) error {
	reg, err := m.store.Load()
	if err != nil {
		return fmt.Errorf("load registry failed: %w", err)
	}

	idx := findFeatureIndex(reg, featureName)
	if idx < 0 {
		return fmt.Errorf("feature %q not found", featureName)
	}
	feature := reg.Features[idx]

	failures := make([]string, 0)
	if feature.TmuxSessionName != "" {
		if err := tmuxops.KillSession(feature.TmuxSessionName); err != nil {
			failures = append(failures, fmt.Sprintf("tmux session %s: %v", feature.TmuxSessionName, err))
		}
	}

	for _, repo := range feature.Repos {
		if repo.RunPID > 0 {
			if _, err := stopProcessGracefully(repo.RunPID, repoStopGracePeriod, repoStopForceWait); err != nil {
				failures = append(failures, fmt.Sprintf("%s: stop run process (pid %d) failed: %v", repo.RepoKey, repo.RunPID, err))
				continue
			}
		}

		_, statErr := os.Stat(repo.WorktreePath)
		if errors.Is(statErr, os.ErrNotExist) {
			continue
		}
		if statErr != nil {
			failures = append(failures, fmt.Sprintf("%s: inspect failed: %v", repo.RepoKey, statErr))
			continue
		}
		if err := gitops.RemoveWorktree(repo.SourceRepoPath, repo.WorktreePath, force); err != nil {
			if force {
				if rmErr := os.RemoveAll(repo.WorktreePath); rmErr != nil {
					failures = append(failures, fmt.Sprintf("%s: %v; fallback remove path failed: %v", repo.RepoKey, err, rmErr))
					continue
				}
				continue
			}
			failures = append(failures, fmt.Sprintf("%s: %v", repo.RepoKey, err))
		}
	}

	if len(failures) > 0 {
		return fmt.Errorf("failed to remove all worktrees for feature %q:\n- %s", featureName, strings.Join(failures, "\n- "))
	}
	if err := os.RemoveAll(feature.RootTmpPath); err != nil {
		return fmt.Errorf("cleanup root tmp path %q failed: %w", feature.RootTmpPath, err)
	}

	reg.Features = append(reg.Features[:idx], reg.Features[idx+1:]...)
	if err := m.store.Save(reg); err != nil {
		return fmt.Errorf("save registry failed: %w", err)
	}
	return nil
}

func (m *Manager) InspectInfo(featureName string) (InspectInfo, error) {
	feature, err := m.GetFeature(featureName)
	if err != nil {
		return InspectInfo{}, err
	}
	if feature.TmuxSessionName == "" {
		return InspectInfo{}, fmt.Errorf("feature %q does not have a tracked tmux session", featureName)
	}
	return InspectInfo{
		FeatureName:   feature.FeatureName,
		TmuxSession:   feature.TmuxSessionName,
		AttachCommand: fmt.Sprintf("tmux attach-session -t %s", feature.TmuxSessionName),
		RootTmpPath:   feature.RootTmpPath,
	}, nil
}

func (m *Manager) AttachFeatureSession(featureName string) error {
	info, err := m.InspectInfo(featureName)
	if err != nil {
		return err
	}
	return tmuxops.AttachOrSwitch(info.TmuxSession)
}

func NormalizeSessionProvider(provider string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(provider))
	if normalized == "" {
		return DefaultSessionProvider, nil
	}
	switch normalized {
	case SessionProviderClaude, SessionProviderCodex:
		return normalized, nil
	default:
		return "", fmt.Errorf("unsupported session provider %q (expected %q or %q)", provider, SessionProviderClaude, SessionProviderCodex)
	}
}

func EnsureCodexBypassFlag(command string) string {
	command = strings.TrimSpace(command)
	if command == "" || strings.Contains(command, CodexBypassFlag) {
		return command
	}
	return command + " " + CodexBypassFlag
}

func ValidateFeatureName(featureName string) error {
	if featureName == "" {
		return errors.New("feature name cannot be empty")
	}
	if strings.HasPrefix(featureName, "/") || strings.HasSuffix(featureName, "/") {
		return errors.New("feature name cannot start or end with '/'")
	}

	segments := strings.Split(featureName, "/")
	for _, seg := range segments {
		if seg == "" {
			return errors.New("feature name cannot contain empty path segments ('//')")
		}
		if seg == "." || seg == ".." {
			return errors.New("feature name cannot contain '.' or '..' segments")
		}
		if !featureNameSegmentPattern.MatchString(seg) {
			return fmt.Errorf("feature segment %q can only contain letters, numbers, dot, underscore, and hyphen", seg)
		}
	}
	return nil
}

func WorkspaceKeyFromFeature(featureName string) string {
	return url.PathEscape(featureName)
}

func findFeatureIndex(reg *model.Registry, featureName string) int {
	for i, feature := range reg.Features {
		if feature.FeatureName == featureName {
			return i
		}
	}
	return -1
}

func findRepoIndex(reg *model.Registry, repoKey string) int {
	for i, repo := range reg.Repos {
		if repo.Key == repoKey {
			return i
		}
	}
	return -1
}

func (m *Manager) branchNameFromFeature(featureName string) string {
	if strings.Contains(featureName, "/") {
		return featureName
	}
	return m.branchPrefix + featureName
}

func (m *Manager) tmuxSessionNameFromFeature(featureName string) string {
	const maxBaseLen = 30
	base := strings.ToLower(featureName)
	base = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, base)
	base = strings.Trim(base, "_-")
	if base == "" {
		base = "feature"
	}
	if len(base) > maxBaseLen {
		base = base[:maxBaseLen]
	}

	sum := sha1.Sum([]byte(featureName))
	hash := hex.EncodeToString(sum[:])[:8]
	return fmt.Sprintf("%s_%s_%s", m.tmuxSessionPrefix, base, hash)
}

func (m *Manager) rollbackCreate(
	worktrees []model.RepoWorktree,
	branches []createdBranch,
	rootTmpPath string,
	sessionName string,
) []string {
	warnings := make([]string, 0)

	if sessionName != "" {
		if err := tmuxops.KillSession(sessionName); err != nil {
			warnings = append(warnings, fmt.Sprintf("rollback kill tmux session %s failed: %v", sessionName, err))
		}
	}

	for i := len(worktrees) - 1; i >= 0; i-- {
		wt := worktrees[i]
		if err := gitops.RemoveWorktree(wt.SourceRepoPath, wt.WorktreePath, true); err != nil {
			warnings = append(warnings, fmt.Sprintf("rollback remove worktree %s failed: %v", wt.WorktreePath, err))
		}
	}

	for i := len(branches) - 1; i >= 0; i-- {
		branch := branches[i]
		if err := gitops.DeleteBranch(branch.repoPath, branch.branchName); err != nil {
			warnings = append(warnings, fmt.Sprintf("rollback delete branch %s (%s) failed: %v", branch.branchName, branch.repoPath, err))
		}
	}

	if err := os.RemoveAll(rootTmpPath); err != nil {
		warnings = append(warnings, fmt.Sprintf("rollback cleanup %s failed: %v", rootTmpPath, err))
	}
	return warnings
}

func withRollback(cause error, warnings []string) error {
	if len(warnings) == 0 {
		return cause
	}
	return fmt.Errorf("%w; rollback warnings:\n- %s", cause, strings.Join(warnings, "\n- "))
}

func runScriptOnce(scriptPath string, worktreePath string, timeout time.Duration) (string, error) {
	resolvedPath := resolveScriptPath(scriptPath, worktreePath)
	if _, err := os.Stat(resolvedPath); err != nil {
		return "", fmt.Errorf("script path %q is not accessible: %w", resolvedPath, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", resolvedPath)
	cmd.Dir = worktreePath
	outputBytes, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(outputBytes))
	if ctx.Err() == context.DeadlineExceeded {
		if output == "" {
			output = "timeout exceeded"
		} else {
			output = output + "\ntimeout exceeded"
		}
		return output, fmt.Errorf("script timed out after %s", timeout)
	}
	if err != nil {
		return output, err
	}
	return output, nil
}

func startScriptDetached(scriptPath string, worktreePath string, featureName string, repoKey string) (string, int, error) {
	resolvedPath := resolveScriptPath(scriptPath, worktreePath)
	if _, err := os.Stat(resolvedPath); err != nil {
		return "", 0, fmt.Errorf("run script path %q is not accessible: %w", resolvedPath, err)
	}

	logDir := filepath.Join(os.TempDir(), "worktree-cli", "repo-runtime-logs", WorkspaceKeyFromFeature(featureName))
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", 0, fmt.Errorf("create log directory failed: %w", err)
	}
	logPath := filepath.Join(logDir, fmt.Sprintf("%s-%d.log", repoKey, time.Now().Unix()))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", 0, fmt.Errorf("open log file failed: %w", err)
	}

	cmd := exec.Command("bash", resolvedPath)
	cmd.Dir = worktreePath
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return "", 0, fmt.Errorf("start run script failed: %w", err)
	}
	runPID := cmd.Process.Pid
	_ = cmd.Process.Release()
	_ = logFile.Close()
	return logPath, runPID, nil
}

func stopProcessGracefully(pid int, gracePeriod time.Duration, forceWait time.Duration) (string, error) {
	if pid <= 0 {
		return "run script is not currently running", nil
	}
	if !isProcessRunning(pid) {
		return fmt.Sprintf("run script process %d was already stopped", pid), nil
	}

	if err := signalProcessGroup(pid, syscall.SIGTERM); err != nil && !isProcessGoneErr(err) {
		return "", fmt.Errorf("send SIGTERM to run process %d failed: %w", pid, err)
	}
	if waitForProcessExit(pid, gracePeriod) {
		return fmt.Sprintf("run script stopped gracefully (pid %d)", pid), nil
	}

	if err := signalProcessGroup(pid, syscall.SIGKILL); err != nil && !isProcessGoneErr(err) {
		return "", fmt.Errorf("send SIGKILL to run process %d failed: %w", pid, err)
	}
	if waitForProcessExit(pid, forceWait) {
		return fmt.Sprintf("run script force-stopped after timeout (pid %d)", pid), nil
	}
	return "", fmt.Errorf("run script process %d did not stop after SIGKILL", pid)
}

func signalProcessGroup(pid int, sig syscall.Signal) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, sig); err == nil {
		return nil
	} else if err != syscall.ESRCH {
		// Fall back to direct PID signaling for cases where process group signaling
		// is unavailable (for example, processes started before PGID tracking).
		proc, findErr := os.FindProcess(pid)
		if findErr != nil {
			return findErr
		}
		return proc.Signal(sig)
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Signal(sig)
}

func waitForProcessExit(pid int, timeout time.Duration) bool {
	if pid <= 0 {
		return true
	}
	if timeout <= 0 {
		return !isProcessRunning(pid)
	}

	deadline := time.Now().Add(timeout)
	for {
		if !isProcessRunning(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(120 * time.Millisecond)
	}
}

func isProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}

	if runtime.GOOS == "linux" {
		statPath := fmt.Sprintf("/proc/%d/stat", pid)
		data, err := os.ReadFile(statPath)
		if err == nil {
			parts := strings.Fields(string(data))
			if len(parts) >= 3 {
				state := parts[2]
				if state == "Z" || state == "X" {
					return false
				}
			}
			return true
		}
		if errors.Is(err, os.ErrNotExist) {
			return false
		}
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	if err == nil {
		return true
	}
	return !isProcessGoneErr(err)
}

func isProcessGoneErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ESRCH) || errors.Is(err, os.ErrProcessDone) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "process already finished")
}

func resolveRepoRunLogPath(featureName string, repoKey string, preferredPath string) (string, error) {
	if preferredPath != "" {
		if _, err := os.Stat(preferredPath); err == nil {
			return filepath.Clean(preferredPath), nil
		}
	}

	logDir := filepath.Join(os.TempDir(), "worktree-cli", "repo-runtime-logs", WorkspaceKeyFromFeature(featureName))
	matches, err := filepath.Glob(filepath.Join(logDir, fmt.Sprintf("%s-*.log", repoKey)))
	if err != nil {
		return "", fmt.Errorf("resolve log files failed: %w", err)
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no run logs found for repo %q in feature %q", repoKey, featureName)
	}

	latestPath := ""
	var latestMod time.Time
	for _, candidate := range matches {
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() {
			continue
		}
		if latestPath == "" || info.ModTime().After(latestMod) {
			latestPath = candidate
			latestMod = info.ModTime()
		}
	}
	if latestPath == "" {
		return "", fmt.Errorf("no readable run logs found for repo %q in feature %q", repoKey, featureName)
	}
	return filepath.Clean(latestPath), nil
}

func tailLogContent(content string, lines int, charLimit int) (string, bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	normalized = strings.TrimRight(normalized, "\n")
	if normalized == "" {
		return "", false
	}

	parts := strings.Split(normalized, "\n")
	truncated := false
	if lines > 0 && len(parts) > lines {
		parts = parts[len(parts)-lines:]
		truncated = true
	}
	out := strings.Join(parts, "\n")

	if charLimit > 0 && len(out) > charLimit {
		out = out[len(out)-charLimit:]
		if cut := strings.Index(out, "\n"); cut >= 0 {
			out = out[cut+1:]
		}
		truncated = true
	}
	return out, truncated
}

func inferImageExtension(fileName string, mimeType string) string {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(fileName)))
	if isSupportedImageExt(ext) {
		return ext
	}

	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/bmp":
		return ".bmp"
	case "image/heic":
		return ".heic"
	case "image/heif":
		return ".heif"
	default:
		return ".png"
	}
}

func isSupportedImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".heic", ".heif":
		return true
	default:
		return false
	}
}

func resolveScriptPath(scriptPath string, worktreePath string) string {
	candidate := expandHome(strings.TrimSpace(scriptPath))
	if filepath.IsAbs(candidate) {
		return filepath.Clean(candidate)
	}
	return filepath.Clean(filepath.Join(worktreePath, candidate))
}

func formatScriptMessage(prefix string, output string) string {
	output = strings.TrimSpace(output)
	if output == "" {
		return prefix
	}
	if len(output) > maxScriptOutputChars {
		output = output[:maxScriptOutputChars] + "..."
	}
	return fmt.Sprintf("%s: %s", prefix, output)
}

func expandHome(path string) string {
	if path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return home
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}
