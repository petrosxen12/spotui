//go:build !linux

package spotifyd

import "context"

const Supported = false

func (m *Manager) Status(context.Context) (Status, error) {
	return Status{ProcessState: ProcessStateStopped, Message: ErrUnsupported.Error(), RuntimeFiles: m.files}, nil
}

func (m *Manager) Start(context.Context) (Status, error) { return Status{}, ErrUnsupported }
func (m *Manager) Stop(context.Context) error            { return nil }
func (m *Manager) Reset(context.Context) error           { return nil }
