package service

import (
	"agent-orchestrator/internal/config"
	"agent-orchestrator/internal/gitops"
	"agent-orchestrator/internal/model"
	"agent-orchestrator/internal/registry"
	"agent-orchestrator/internal/tmuxops"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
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
)

const ClaudeCmdEnvVar = "WORKTREE_CLI_CLAUDE_CMD"

var featureNameSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

type ManagerOptions struct {
	ConfigPath        string
	RegistryPath      string
	BranchPrefix      string
	WorkspaceRootDir  string
	ClaudeCommand     string
	TmuxSessionPrefix string
}

type Manager struct {
	store             *registry.Store
	configPath        string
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
	Key  string `json:"key"`
	Path string `json:"path"`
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

	configPath, err := config.ResolveConfigPath(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("resolve config path failed: %w", err)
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
		configPath:        configPath,
		branchPrefix:      branchPrefix,
		workspaceRootDir:  workspaceRootDir,
		claudeCommand:     claudeCommand,
		tmuxSessionPrefix: tmuxSessionPrefix,
	}, nil
}

func (m *Manager) RegistryPath() string {
	return m.store.Path()
}

func (m *Manager) ConfigPath() string {
	return m.configPath
}

func (m *Manager) ClaudeCommand() string {
	return m.claudeCommand
}

func (m *Manager) AvailableRepos() (map[string]string, []string, error) {
	repoMap, err := config.LoadRepos(m.configPath)
	if err != nil {
		return nil, nil, err
	}
	repoKeys := config.SortedRepoKeys(repoMap)
	return repoMap, repoKeys, nil
}

func (m *Manager) AvailableRepoConfigs() ([]RepoConfig, error) {
	repoMap, repoKeys, err := m.AvailableRepos()
	if err != nil {
		return nil, err
	}

	out := make([]RepoConfig, 0, len(repoKeys))
	for _, key := range repoKeys {
		out = append(out, RepoConfig{Key: key, Path: repoMap[key]})
	}
	return out, nil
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
			if err := gitops.CreateBranch(repoPath, branchName); err != nil {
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
		if err := gitops.CreateBranch(repoPath, branchName); err != nil {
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
