package registry

import (
	"agent-orchestrator/internal/model"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	registryDirName  = "worktree-cli"
	registryFileName = "features.json"
)

type Store struct {
	path string
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Path() string {
	return s.path
}

func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, registryDirName, registryFileName), nil
}

func (s *Store) Load() (*model.Registry, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return &model.Registry{
			Repos:    []model.RepoRecord{},
			Features: []model.FeatureRecord{},
		}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return &model.Registry{
			Repos:    []model.RepoRecord{},
			Features: []model.FeatureRecord{},
		}, nil
	}

	var reg model.Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, err
	}
	if reg.Features == nil {
		reg.Features = []model.FeatureRecord{}
	}
	if reg.Repos == nil {
		reg.Repos = []model.RepoRecord{}
	}
	return &reg, nil
}

func (s *Store) Save(reg *model.Registry) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}
