package service

import (
	"path/filepath"
	"testing"
)

func TestNormalizeSessionProvider(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{
			name:  "empty defaults to claude",
			input: "",
			want:  SessionProviderClaude,
		},
		{
			name:  "explicit claude",
			input: "claude",
			want:  SessionProviderClaude,
		},
		{
			name:  "explicit codex mixed case",
			input: " CoDeX ",
			want:  SessionProviderCodex,
		},
		{
			name:    "invalid provider",
			input:   "gpt",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeSessionProvider(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (provider=%q)", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("provider mismatch: got=%q want=%q", got, tt.want)
			}
		})
	}
}

func TestLaunchCommandForProvider(t *testing.T) {
	mgr, err := NewManager(ManagerOptions{
		RegistryPath:  filepath.Join(t.TempDir(), "features.json"),
		ClaudeCommand: "claude --print",
		CodexCommand:  "codex --print",
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	claudeCmd, err := mgr.LaunchCommandForProvider(SessionProviderClaude)
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(claude) failed: %v", err)
	}
	if claudeCmd != "claude --print" {
		t.Fatalf("claude command mismatch: got=%q", claudeCmd)
	}

	codexCmd, err := mgr.LaunchCommandForProvider(SessionProviderCodex)
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(codex) failed: %v", err)
	}
	wantCodexCmd := "codex --print " + CodexBypassFlag
	if codexCmd != wantCodexCmd {
		t.Fatalf("codex command mismatch: got=%q want=%q", codexCmd, wantCodexCmd)
	}
}

func TestLaunchCommandForProviderReadsEnvDefaults(t *testing.T) {
	t.Setenv(ClaudeCmdEnvVar, "claude --env")
	t.Setenv(CodexCmdEnvVar, "codex --env")

	mgr, err := NewManager(ManagerOptions{
		RegistryPath: filepath.Join(t.TempDir(), "features.json"),
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	claudeCmd, err := mgr.LaunchCommandForProvider("")
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(default) failed: %v", err)
	}
	if claudeCmd != "claude --env" {
		t.Fatalf("default provider command mismatch: got=%q", claudeCmd)
	}

	codexCmd, err := mgr.LaunchCommandForProvider(SessionProviderCodex)
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(codex) failed: %v", err)
	}
	wantCodexCmd := "codex --env " + CodexBypassFlag
	if codexCmd != wantCodexCmd {
		t.Fatalf("codex env command mismatch: got=%q", codexCmd)
	}
}

func TestCodexLaunchCommandForProviderIncludesBypassFlag(t *testing.T) {
	mgr, err := NewManager(ManagerOptions{
		RegistryPath: filepath.Join(t.TempDir(), "features.json"),
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	codexCmd, err := mgr.LaunchCommandForProvider(SessionProviderCodex)
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(codex) failed: %v", err)
	}
	if codexCmd != DefaultCodexCmd {
		t.Fatalf("codex command mismatch: got=%q want=%q", codexCmd, DefaultCodexCmd)
	}
}

func TestCodexEnvLaunchCommandGetsBypassFlag(t *testing.T) {
	t.Setenv(CodexCmdEnvVar, "codex --model gpt-5.4")

	mgr, err := NewManager(ManagerOptions{
		RegistryPath: filepath.Join(t.TempDir(), "features.json"),
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	codexCmd, err := mgr.LaunchCommandForProvider(SessionProviderCodex)
	if err != nil {
		t.Fatalf("LaunchCommandForProvider(codex) failed: %v", err)
	}
	want := "codex --model gpt-5.4 " + CodexBypassFlag
	if codexCmd != want {
		t.Fatalf("codex env command mismatch: got=%q want=%q", codexCmd, want)
	}
}

func TestCodexFeatureRecoveryCommandGetsBypassFlag(t *testing.T) {
	mgr, err := NewManager(ManagerOptions{
		RegistryPath: filepath.Join(t.TempDir(), "features.json"),
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	codexCmd, err := mgr.LaunchCommandForFeature(SessionProviderCodex, "codex --model gpt-5.4", "")
	if err != nil {
		t.Fatalf("LaunchCommandForFeature(codex) failed: %v", err)
	}
	want := "codex --model gpt-5.4 " + CodexBypassFlag
	if codexCmd != want {
		t.Fatalf("codex recovery command mismatch: got=%q want=%q", codexCmd, want)
	}
}
