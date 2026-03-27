package service

import (
	"agent-orchestrator/internal/gitops"
	"agent-orchestrator/internal/model"
	"agent-orchestrator/internal/registry"
	"agent-orchestrator/internal/tmuxops"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	DefaultBranchPrefix     = "feature/"
	DefaultWorkspaceRootDir = "dev-workspaces"
	DefaultClaudeCmd        = "claude"
	DefaultTmuxSessionPrefx = "wtc"
	readinessAttempts       = 10
	readinessInterval       = 2 * time.Second
	scriptTimeout           = 90 * time.Second
	maxScriptOutputChars    = 600
)

const ClaudeCmdEnvVar = "WORKTREE_CLI_CLAUDE_CMD"

var featureNameSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
var repoKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type ManagerOptions struct {
	RegistryPath      string
	BranchPrefix      string
	WorkspaceRootDir  string
	ClaudeCommand     string
	TmuxSessionPrefix string
}

type Manager struct {
	store             *registry.Store
	branchPrefix      string
	workspaceRootDir  string
	claudeCommand     string
	tmuxSessionPrefix string
}

type CreateFeatureInput struct {
	FeatureName string   `json:"feature_name"`
	RepoKeys    []string `json:"repo_keys"`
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

type RepoScriptStepStatus struct {
	ScriptPath string `json:"script_path,omitempty"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
}

type StartRepoForFeatureResult struct {
	FeatureName    string               `json:"feature_name"`
	RepoKey        string               `json:"repo_key"`
	WorktreePath   string               `json:"worktree_path"`
	PreStart       RepoScriptStepStatus `json:"pre_start"`
	RunScript      RepoScriptStepStatus `json:"run_script"`
	ReadinessCheck RepoScriptStepStatus `json:"readiness_check"`
	Running        bool                 `json:"running"`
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
		workspaceRootDir = DefaultWorkspaceRootDir
	}

	claudeCommand := strings.TrimSpace(opts.ClaudeCommand)
	if claudeCommand == "" {
		claudeCommand = strings.TrimSpace(os.Getenv(ClaudeCmdEnvVar))
	}
	if claudeCommand == "" {
		claudeCommand = DefaultClaudeCmd
	}

	tmuxSessionPrefix := strings.TrimSpace(opts.TmuxSessionPrefix)
	if tmuxSessionPrefix == "" {
		tmuxSessionPrefix = DefaultTmuxSessionPrefx
	}

	return &Manager{
		store:             registry.NewStore(storePath),
		branchPrefix:      branchPrefix,
		workspaceRootDir:  workspaceRootDir,
		claudeCommand:     claudeCommand,
		tmuxSessionPrefix: tmuxSessionPrefix,
	}, nil
}

func (m *Manager) RegistryPath() string {
	return m.store.Path()
}

func (m *Manager) ClaudeCommand() string {
	return m.claudeCommand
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
	rootTmpPath := filepath.Join(os.TempDir(), m.workspaceRootDir, workspaceKey)
	if _, statErr := os.Stat(rootTmpPath); statErr == nil {
		return model.FeatureRecord{}, fmt.Errorf("tmp workspace path already exists: %s", rootTmpPath)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return model.FeatureRecord{}, fmt.Errorf("cannot inspect tmp workspace path %s: %w", rootTmpPath, statErr)
	}

	branchName := m.branchNameFromFeature(input.FeatureName)
	sessionName := m.tmuxSessionNameFromFeature(input.FeatureName)

	if err := tmuxops.EnsureTmux(); err != nil {
		return model.FeatureRecord{}, err
	}
	if err := tmuxops.ValidateShellCommand(m.claudeCommand); err != nil {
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

	if err := tmuxops.CreateSession(sessionName, rootTmpPath, m.claudeCommand); err != nil {
		rollbackWarnings := m.rollbackCreate(createdWorktrees, createdBranches, rootTmpPath, sessionName)
		return model.FeatureRecord{}, withRollback(err, rollbackWarnings)
	}

	record := model.FeatureRecord{
		FeatureName:      input.FeatureName,
		CreatedAt:        time.Now().UTC(),
		RootTmpPath:      rootTmpPath,
		TmuxSessionName:  sessionName,
		ClaudeLaunchCmd:  m.claudeCommand,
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
	for _, repo := range feature.Repos {
		if repo.RepoKey == repoKey {
			worktreePath = repo.WorktreePath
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
		logPath, runErr := startScriptDetached(repoCfg.RunScript, worktreePath, featureName, repoKey)
		if runErr != nil {
			result.RunScript.Status = "failed"
			result.RunScript.Message = runErr.Error()
			return result, nil
		}
		result.RunScript.Status = "started"
		result.RunScript.Message = fmt.Sprintf("run script started (logs: %s)", logPath)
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

func startScriptDetached(scriptPath string, worktreePath string, featureName string, repoKey string) (string, error) {
	resolvedPath := resolveScriptPath(scriptPath, worktreePath)
	if _, err := os.Stat(resolvedPath); err != nil {
		return "", fmt.Errorf("run script path %q is not accessible: %w", resolvedPath, err)
	}

	logDir := filepath.Join(os.TempDir(), "worktree-cli", "repo-runtime-logs", WorkspaceKeyFromFeature(featureName))
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return "", fmt.Errorf("create log directory failed: %w", err)
	}
	logPath := filepath.Join(logDir, fmt.Sprintf("%s-%d.log", repoKey, time.Now().Unix()))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return "", fmt.Errorf("open log file failed: %w", err)
	}

	cmd := exec.Command("bash", resolvedPath)
	cmd.Dir = worktreePath
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return "", fmt.Errorf("start run script failed: %w", err)
	}
	_ = cmd.Process.Release()
	_ = logFile.Close()
	return logPath, nil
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
