package service

import (
	"agent-orchestrator/internal/model"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRepoRunLogsUsesPersistedLogPath(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	registryPath := filepath.Join(tmpDir, "features.json")
	logPath := filepath.Join(tmpDir, "api-server.log")
	if err := os.WriteFile(logPath, []byte("line1\nline2\nline3\n"), 0o644); err != nil {
		t.Fatalf("write log file: %v", err)
	}

	reg := model.Registry{
		Repos: []model.RepoRecord{
			{Key: "api-server", Path: "/tmp/source-api"},
		},
		Features: []model.FeatureRecord{
			{
				FeatureName: "feat-logs-persisted",
				Repos: []model.RepoWorktree{
					{
						RepoKey:      "api-server",
						WorktreePath: "/tmp/worktree-api",
						RunLogPath:   logPath,
					},
				},
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	result, err := mgr.RepoRunLogs(RepoRunLogsInput{
		FeatureName: "feat-logs-persisted",
		RepoKey:     "api-server",
		Lines:       2,
	})
	if err != nil {
		t.Fatalf("RepoRunLogs failed: %v", err)
	}

	if result.LogPath != logPath {
		t.Fatalf("expected log path %q, got %q", logPath, result.LogPath)
	}
	if result.Content != "line2\nline3" {
		t.Fatalf("unexpected tail content: %q", result.Content)
	}
	if !result.Truncated {
		t.Fatalf("expected truncated=true when tailing 2 lines from 3 lines")
	}
}

func TestRepoRunLogsFallsBackToLatestLogFile(t *testing.T) {
	t.Parallel()

	featureName := "feat-logs-fallback-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	workspaceKey := WorkspaceKeyFromFeature(featureName)
	logDir := filepath.Join(os.TempDir(), "worktree-cli", "repo-runtime-logs", workspaceKey)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatalf("mkdir log dir: %v", err)
	}

	oldLog := filepath.Join(logDir, "enterprise-ui-1.log")
	newLog := filepath.Join(logDir, "enterprise-ui-2.log")
	if err := os.WriteFile(oldLog, []byte("old-log\n"), 0o644); err != nil {
		t.Fatalf("write old log: %v", err)
	}
	if err := os.WriteFile(newLog, []byte("new-log\n"), 0o644); err != nil {
		t.Fatalf("write new log: %v", err)
	}
	now := time.Now()
	if err := os.Chtimes(oldLog, now.Add(-2*time.Minute), now.Add(-2*time.Minute)); err != nil {
		t.Fatalf("chtimes old log: %v", err)
	}
	if err := os.Chtimes(newLog, now, now); err != nil {
		t.Fatalf("chtimes new log: %v", err)
	}
	t.Cleanup(func() {
		_ = os.RemoveAll(logDir)
	})

	tmpDir := t.TempDir()
	registryPath := filepath.Join(tmpDir, "features.json")
	reg := model.Registry{
		Repos: []model.RepoRecord{
			{Key: "enterprise-ui", Path: "/tmp/source-ui"},
		},
		Features: []model.FeatureRecord{
			{
				FeatureName: featureName,
				Repos: []model.RepoWorktree{
					{
						RepoKey:      "enterprise-ui",
						WorktreePath: "/tmp/worktree-ui",
					},
				},
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	result, err := mgr.RepoRunLogs(RepoRunLogsInput{
		FeatureName: featureName,
		RepoKey:     "enterprise-ui",
		Lines:       200,
	})
	if err != nil {
		t.Fatalf("RepoRunLogs failed: %v", err)
	}

	if result.LogPath != newLog {
		t.Fatalf("expected newest log %q, got %q", newLog, result.LogPath)
	}
	if result.Content != "new-log" {
		t.Fatalf("unexpected log content: %q", result.Content)
	}
}

func TestTailLogContent(t *testing.T) {
	t.Parallel()

	out, truncated := tailLogContent("a\nb\nc\n", 2, 1024)
	if out != "b\nc" {
		t.Fatalf("unexpected line tail: %q", out)
	}
	if !truncated {
		t.Fatalf("expected truncated=true for line tail")
	}

	out, truncated = tailLogContent("1234567890", 10, 4)
	if out != "7890" {
		t.Fatalf("unexpected char tail: %q", out)
	}
	if !truncated {
		t.Fatalf("expected truncated=true for char tail")
	}
}

func TestStartRepoForFeatureWritesAndReadsRunLogs(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	worktreePath := filepath.Join(tmpDir, "worktree")
	if err := os.MkdirAll(worktreePath, 0o755); err != nil {
		t.Fatalf("mkdir worktree: %v", err)
	}

	runScript := filepath.Join(tmpDir, "run.sh")
	scriptBody := "#!/usr/bin/env bash\nset -euo pipefail\necho 'runtime-log-line'\n"
	if err := os.WriteFile(runScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatalf("write run script: %v", err)
	}

	registryPath := filepath.Join(tmpDir, "features.json")
	featureName := "feat-run-log-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	reg := model.Registry{
		Repos: []model.RepoRecord{
			{
				Key:       "api-server",
				Path:      "/tmp/source-api",
				RunScript: runScript,
			},
		},
		Features: []model.FeatureRecord{
			{
				FeatureName: featureName,
				Repos: []model.RepoWorktree{
					{
						RepoKey:      "api-server",
						WorktreePath: worktreePath,
					},
				},
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	startResult, err := mgr.StartRepoForFeature(StartRepoForFeatureInput{
		FeatureName: featureName,
		RepoKey:     "api-server",
	})
	if err != nil {
		t.Fatalf("StartRepoForFeature failed: %v", err)
	}
	if startResult.RunScript.Status != "started" {
		t.Fatalf("expected run script status started, got %q (%s)", startResult.RunScript.Status, startResult.RunScript.Message)
	}
	if startResult.RunLogPath == "" {
		t.Fatalf("expected run_log_path to be set")
	}

	var logs RepoRunLogsResult
	found := false
	for attempt := 0; attempt < 20; attempt++ {
		logs, err = mgr.RepoRunLogs(RepoRunLogsInput{
			FeatureName: featureName,
			RepoKey:     "api-server",
			Lines:       50,
		})
		if err == nil && logs.Content != "" {
			found = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !found {
		t.Fatalf("expected non-empty runtime logs, got err=%v content=%q", err, logs.Content)
	}
	if !strings.Contains(logs.Content, "runtime-log-line") {
		t.Fatalf("expected runtime log content to include marker, got %q", logs.Content)
	}
}

func TestStopRepoForFeatureStopsRunScriptGracefully(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	worktreePath := filepath.Join(tmpDir, "worktree")
	if err := os.MkdirAll(worktreePath, 0o755); err != nil {
		t.Fatalf("mkdir worktree: %v", err)
	}

	runScript := filepath.Join(tmpDir, "run.sh")
	scriptBody := "#!/usr/bin/env bash\nset -euo pipefail\ntrap 'echo graceful-stop >> \"${PWD}/stop-marker.log\"; exit 0' TERM INT\nwhile true; do echo runtime-loop; sleep 1; done\n"
	if err := os.WriteFile(runScript, []byte(scriptBody), 0o755); err != nil {
		t.Fatalf("write run script: %v", err)
	}

	registryPath := filepath.Join(tmpDir, "features.json")
	featureName := "feat-stop-repo-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	reg := model.Registry{
		Repos: []model.RepoRecord{
			{
				Key:       "api-server",
				Path:      "/tmp/source-api",
				RunScript: runScript,
			},
		},
		Features: []model.FeatureRecord{
			{
				FeatureName: featureName,
				Repos: []model.RepoWorktree{
					{
						RepoKey:      "api-server",
						WorktreePath: worktreePath,
					},
				},
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	startResult, err := mgr.StartRepoForFeature(StartRepoForFeatureInput{
		FeatureName: featureName,
		RepoKey:     "api-server",
	})
	if err != nil {
		t.Fatalf("StartRepoForFeature failed: %v", err)
	}
	if startResult.RunScript.Status != "started" {
		t.Fatalf("expected start status started, got %q (%s)", startResult.RunScript.Status, startResult.RunScript.Message)
	}

	current := readRegistryForTest(t, registryPath)
	runPID := current.Features[0].Repos[0].RunPID
	if runPID <= 0 {
		t.Fatalf("expected persisted run pid > 0, got %d", runPID)
	}
	if !isProcessRunning(runPID) {
		t.Fatalf("expected process %d to be running", runPID)
	}

	stopResult, err := mgr.StopRepoForFeature(StopRepoForFeatureInput{
		FeatureName: featureName,
		RepoKey:     "api-server",
	})
	if err != nil {
		t.Fatalf("StopRepoForFeature failed: %v", err)
	}
	if stopResult.RunScript.Status != "stopped" {
		t.Fatalf("expected stop status stopped, got %q (%s)", stopResult.RunScript.Status, stopResult.RunScript.Message)
	}

	if isProcessRunning(runPID) {
		t.Fatalf("expected process %d to be stopped", runPID)
	}

	current = readRegistryForTest(t, registryPath)
	if got := current.Features[0].Repos[0].RunPID; got != 0 {
		t.Fatalf("expected persisted run pid to be cleared, got %d", got)
	}
}

func TestStopRepoForFeatureWhenNotRunning(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	worktreePath := filepath.Join(tmpDir, "worktree")
	if err := os.MkdirAll(worktreePath, 0o755); err != nil {
		t.Fatalf("mkdir worktree: %v", err)
	}

	runScript := filepath.Join(tmpDir, "run.sh")
	if err := os.WriteFile(runScript, []byte("#!/usr/bin/env bash\necho noop\n"), 0o755); err != nil {
		t.Fatalf("write run script: %v", err)
	}

	registryPath := filepath.Join(tmpDir, "features.json")
	featureName := "feat-stop-not-running-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	reg := model.Registry{
		Repos: []model.RepoRecord{
			{
				Key:       "api-server",
				Path:      "/tmp/source-api",
				RunScript: runScript,
			},
		},
		Features: []model.FeatureRecord{
			{
				FeatureName: featureName,
				Repos: []model.RepoWorktree{
					{
						RepoKey:      "api-server",
						WorktreePath: worktreePath,
					},
				},
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	stopResult, err := mgr.StopRepoForFeature(StopRepoForFeatureInput{
		FeatureName: featureName,
		RepoKey:     "api-server",
	})
	if err != nil {
		t.Fatalf("StopRepoForFeature failed: %v", err)
	}
	if stopResult.RunScript.Status != "not_running" {
		t.Fatalf("expected not_running status, got %q (%s)", stopResult.RunScript.Status, stopResult.RunScript.Message)
	}
}

func TestSavePastedImage(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	rootPath := filepath.Join(tmpDir, "workspace-root")
	registryPath := filepath.Join(tmpDir, "features.json")
	featureName := "feat-paste-image-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	reg := model.Registry{
		Repos: []model.RepoRecord{},
		Features: []model.FeatureRecord{
			{
				FeatureName: featureName,
				RootTmpPath: rootPath,
			},
		},
	}
	writeRegistryForTest(t, registryPath, reg)

	mgr, err := NewManager(ManagerOptions{RegistryPath: registryPath})
	if err != nil {
		t.Fatalf("new manager: %v", err)
	}

	raw := []byte{0x89, 0x50, 0x4E, 0x47, 0x0A}
	data := base64.StdEncoding.EncodeToString(raw)
	path, err := mgr.SavePastedImage(featureName, "clipboard.png", "image/png", data)
	if err != nil {
		t.Fatalf("SavePastedImage failed: %v", err)
	}
	if filepath.Dir(path) != rootPath {
		t.Fatalf("expected pasted image in root path %q, got %q", rootPath, path)
	}
	if filepath.Ext(path) != ".png" {
		t.Fatalf("expected .png extension, got %q", filepath.Ext(path))
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pasted image failed: %v", err)
	}
	if string(content) != string(raw) {
		t.Fatalf("unexpected pasted image content")
	}

	path2, err := mgr.SavePastedImage(featureName, "clipboard-any", "image/png", "data:image/png;base64,"+data)
	if err != nil {
		t.Fatalf("SavePastedImage with data URL failed: %v", err)
	}
	if filepath.Ext(path2) != ".png" {
		t.Fatalf("expected .png extension for data URL payload, got %q", filepath.Ext(path2))
	}
}

func writeRegistryForTest(t *testing.T, path string, reg model.Registry) {
	t.Helper()

	data, err := json.Marshal(reg)
	if err != nil {
		t.Fatalf("marshal registry: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write registry: %v", err)
	}
}

func readRegistryForTest(t *testing.T, path string) model.Registry {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read registry: %v", err)
	}
	var reg model.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		t.Fatalf("unmarshal registry: %v", err)
	}
	return reg
}
