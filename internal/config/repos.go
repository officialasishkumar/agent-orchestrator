package config

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const configPathEnvVar = "WORKTREE_CLI_CONFIG"

func DefaultConfigPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "worktree-cli", "config.yaml"), nil
}

func ResolveConfigPath(cliPath string) (string, error) {
	if path := strings.TrimSpace(cliPath); path != "" {
		return expandHome(path), nil
	}
	if path := strings.TrimSpace(os.Getenv(configPathEnvVar)); path != "" {
		return expandHome(path), nil
	}
	return DefaultConfigPath()
}

func LoadRepos(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("config file not found at %q", path)
		}
		return nil, fmt.Errorf("read config file %q failed: %w", path, err)
	}

	repos, err := parseReposMapYAML(data)
	if err != nil {
		return nil, fmt.Errorf("parse config file %q failed: %w", path, err)
	}
	return repos, nil
}

func SortedRepoKeys(repoMap map[string]string) []string {
	keys := make([]string, 0, len(repoMap))
	for key := range repoMap {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// parseReposMapYAML parses a minimal YAML map with this shape:
// repos:
//
//	repo-key: /abs/path/to/repo
func parseReposMapYAML(data []byte) (map[string]string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNo := 0
	inRepos := false
	reposIndent := -1
	repos := make(map[string]string)

	for scanner.Scan() {
		lineNo++
		raw := scanner.Text()
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		indent := leadingSpaces(raw)
		if !inRepos {
			if trimmed == "repos:" {
				inRepos = true
				reposIndent = indent
			}
			continue
		}

		if indent <= reposIndent {
			break
		}
		if strings.HasPrefix(trimmed, "-") {
			return nil, fmt.Errorf("line %d: list style is not supported; use key: value map under repos", lineNo)
		}

		keyRaw, valueRaw, ok := strings.Cut(trimmed, ":")
		if !ok {
			return nil, fmt.Errorf("line %d: expected <repo-key>: <path>", lineNo)
		}

		key := strings.TrimSpace(keyRaw)
		value := strings.TrimSpace(valueRaw)
		if key == "" {
			return nil, fmt.Errorf("line %d: repo key cannot be empty", lineNo)
		}
		if value == "" {
			return nil, fmt.Errorf("line %d: repo path cannot be empty for key %q", lineNo, key)
		}
		repos[key] = trimQuotes(value)
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return nil, errors.New("no repos found; expected a repos: section with at least one entry")
	}
	return repos, nil
}

func leadingSpaces(line string) int {
	count := 0
	for _, r := range line {
		if r == ' ' {
			count++
			continue
		}
		break
	}
	return count
}

func trimQuotes(value string) string {
	if len(value) < 2 {
		return value
	}
	if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") {
		return value[1 : len(value)-1]
	}
	if strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'") {
		return value[1 : len(value)-1]
	}
	return value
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
