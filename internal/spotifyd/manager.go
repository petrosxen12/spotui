package spotifyd

import "github.com/petrosxen12/spotui/internal/config"

type Manager struct {
	cfg   config.LocalPlayerConfig
	files RuntimeFiles
}

func NewManager(cfg config.LocalPlayerConfig) (*Manager, error) {
	files, err := runtimeFiles()
	if err != nil {
		return nil, err
	}
	cfg.ApplyDefaults()
	return &Manager{
		cfg:   cfg,
		files: files,
	}, nil
}

func (m *Manager) Files() RuntimeFiles {
	return m.files
}
