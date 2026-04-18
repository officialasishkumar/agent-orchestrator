package tmuxops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const DefaultHistoryLimit = 200000

func EnsureTmux() error {
	_, err := exec.LookPath("tmux")
	if err != nil {
		return errors.New("tmux is not installed or not in PATH")
	}
	return nil
}

func ValidateShellCommand(shellCommand string) error {
	shellCommand = strings.TrimSpace(shellCommand)
	if shellCommand == "" {
		return errors.New("launch command cannot be empty")
	}

	parts := strings.Fields(shellCommand)
	if len(parts) == 0 {
		return errors.New("launch command cannot be empty")
	}

	_, err := exec.LookPath(parts[0])
	if err != nil {
		return fmt.Errorf("launch command binary %q not found in PATH", parts[0])
	}
	return nil
}

func SessionExists(name string) (bool, error) {
	cmd := exec.Command("tmux", "has-session", "-t", name)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("checking tmux session %q failed: %w", name, err)
}

func CreateSession(name, workDir, shellCommand string) error {
	if err := EnsureTmux(); err != nil {
		return err
	}

	exists, err := SessionExists(name)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("tmux session %q already exists", name)
	}

	cmd := exec.Command("tmux", "new-session", "-d", "-s", name, "-c", workDir, shellCommand)
	output, err := cmd.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(output))
		if out == "" {
			return fmt.Errorf("create tmux session %q failed: %w", name, err)
		}
		return fmt.Errorf("create tmux session %q failed: %w: %s", name, err, out)
	}
	if err := SetHistoryLimit(name, DefaultHistoryLimit); err != nil {
		return err
	}
	return nil
}

func SetHistoryLimit(name string, limit int) error {
	if err := EnsureTmux(); err != nil {
		return err
	}
	if limit <= 0 {
		limit = DefaultHistoryLimit
	}
	cmd := exec.Command("tmux", "set-option", "-t", name, "history-limit", strconv.Itoa(limit))
	output, err := cmd.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(output))
		if out == "" {
			return fmt.Errorf("set history-limit for session %q failed: %w", name, err)
		}
		return fmt.Errorf("set history-limit for session %q failed: %w: %s", name, err, out)
	}
	return nil
}

func CapturePane(name string, lines int) (string, error) {
	if err := EnsureTmux(); err != nil {
		return "", err
	}
	if lines <= 0 {
		lines = 300
	}
	target := paneTarget(name)
	start := "-" + strconv.Itoa(lines)

	// Try capturing alternate screen first, since interactive TUIs (like Claude)
	// often render there. We intentionally do not pass -e to avoid ANSI escapes.
	args := []string{"capture-pane", "-p", "-J", "-a", "-t", target, "-S", start}
	cmd := exec.Command("tmux", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		fallback := exec.Command("tmux", "capture-pane", "-p", "-J", "-t", target, "-S", start)
		output, err = fallback.CombinedOutput()
	}
	if err != nil {
		out := strings.TrimSpace(string(output))
		if out == "" {
			return "", fmt.Errorf("capture pane for session %q failed: %w", name, err)
		}
		return "", fmt.Errorf("capture pane for session %q failed: %w: %s", name, err, out)
	}
	return string(output), nil
}

func SendCommand(name, command string) error {
	args := make([]string, 0, 2)
	trimmed := strings.TrimSpace(command)
	if trimmed != "" {
		args = append(args, command)
	}
	args = append(args, "C-m")
	return SendKeys(name, args...)
}

func SendKeys(name string, keys ...string) error {
	if err := EnsureTmux(); err != nil {
		return err
	}
	target := paneTarget(name)
	if len(keys) == 0 {
		return nil
	}
	args := []string{"send-keys", "-t", target}
	args = append(args, keys...)

	cmd := exec.Command("tmux", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(output))
		if out == "" {
			return fmt.Errorf("send keys to session %q failed: %w", name, err)
		}
		return fmt.Errorf("send keys to session %q failed: %w: %s", name, err, out)
	}
	return nil
}

func PasteText(name, text string) error {
	if err := EnsureTmux(); err != nil {
		return err
	}
	if text == "" {
		return nil
	}

	target := paneTarget(name)

	load := exec.Command("tmux", "load-buffer", "-")
	load.Stdin = strings.NewReader(text)
	loadOutput, err := load.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(loadOutput))
		if out == "" {
			return fmt.Errorf("load tmux buffer for session %q failed: %w", name, err)
		}
		return fmt.Errorf("load tmux buffer for session %q failed: %w: %s", name, err, out)
	}

	paste := exec.Command("tmux", "paste-buffer", "-d", "-t", target)
	pasteOutput, err := paste.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(pasteOutput))
		if out == "" {
			return fmt.Errorf("paste tmux buffer to session %q failed: %w", name, err)
		}
		return fmt.Errorf("paste tmux buffer to session %q failed: %w: %s", name, err, out)
	}
	return nil
}

func KillSession(name string) error {
	if err := EnsureTmux(); err != nil {
		return err
	}

	exists, err := SessionExists(name)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	cmd := exec.Command("tmux", "kill-session", "-t", name)
	output, err := cmd.CombinedOutput()
	if err != nil {
		out := strings.TrimSpace(string(output))
		if out == "" {
			return fmt.Errorf("kill tmux session %q failed: %w", name, err)
		}
		return fmt.Errorf("kill tmux session %q failed: %w: %s", name, err, out)
	}
	return nil
}

func AttachOrSwitch(name string) error {
	if err := EnsureTmux(); err != nil {
		return err
	}

	exists, err := SessionExists(name)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("tmux session %q not found", name)
	}

	var cmd *exec.Cmd
	if os.Getenv("TMUX") != "" {
		cmd = exec.Command("tmux", "switch-client", "-t", name)
	} else {
		cmd = exec.Command("tmux", "attach-session", "-t", name)
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func paneTarget(sessionName string) string {
	return sessionName + ":0.0"
}
