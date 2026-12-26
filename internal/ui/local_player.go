package ui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
)

type localPlayerStatus struct {
	supported       bool
	binaryAvailable bool
	process         string
	device          string
	message         string
}

type localPlayerAction string

const (
	localPlayerActionStart   localPlayerAction = "start"
	localPlayerActionStop    localPlayerAction = "stop"
	localPlayerActionUse     localPlayerAction = "use"
	localPlayerActionStatus  localPlayerAction = "status"
	localPlayerActionReset   localPlayerAction = "reset"
	localPlayerActionRecover localPlayerAction = "recover"
)

func (s localPlayerStatus) statusLine() string {
	if !s.supported {
		return ""
	}

	state := s.process
	if state == "" {
		if s.binaryAvailable {
			state = "ready"
		} else {
			state = "unavailable"
		}
	}

	line := "Local player: " + state
	if s.device != "" {
		line += "  ·  " + s.device
	}
	if s.message != "" {
		line += "  ·  " + s.message
	}
	return line
}

func fetchLocalPlayerStatusCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		status, err := getLocalPlayerStatus(service)
		return localPlayerStatusMsg{status: status, err: err}
	}
}

func localPlayerStatusActionCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		status, err := getLocalPlayerStatus(service)
		if err != nil {
			return localPlayerActionMsg{text: "Failed to fetch local player status", action: localPlayerActionStatus, err: err}
		}
		return localPlayerActionMsg{
			text:   formatLocalPlayerAction("Fetched local player status", status),
			status: status,
			action: localPlayerActionStatus,
		}
	}
}

func startLocalPlayerCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		err := service.StartLocalPlayer(context.Background())
		if err != nil {
			return localPlayerActionMsg{text: "Failed to start local player", action: localPlayerActionStart, err: err}
		}
		status, statusErr := getLocalPlayerStatus(service)
		if statusErr != nil {
			return localPlayerActionMsg{text: "Started local player", action: localPlayerActionStart, err: nil}
		}
		return localPlayerActionMsg{text: formatLocalPlayerAction("Started local player", status), status: status, action: localPlayerActionStart, err: nil}
	}
}

func stopLocalPlayerCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		err := service.StopLocalPlayer(context.Background())
		if err != nil {
			return localPlayerActionMsg{text: "Failed to stop local player", action: localPlayerActionStop, err: err}
		}
		status, statusErr := getLocalPlayerStatus(service)
		if statusErr != nil {
			return localPlayerActionMsg{text: "Stopped local player", action: localPlayerActionStop, err: nil}
		}
		return localPlayerActionMsg{text: formatLocalPlayerAction("Stopped local player", status), status: status, action: localPlayerActionStop, err: nil}
	}
}

func useLocalPlayerCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		err := service.UseLocalPlayer(context.Background())
		if err != nil {
			return localPlayerActionMsg{text: "Failed to select local player", action: localPlayerActionUse, err: err}
		}
		status, statusErr := getLocalPlayerStatus(service)
		if statusErr != nil {
			return localPlayerActionMsg{text: "Selected local player", action: localPlayerActionUse, err: nil}
		}
		return localPlayerActionMsg{text: formatLocalPlayerAction("Selected local player", status), status: status, action: localPlayerActionUse, err: nil}
	}
}

func resetLocalPlayerCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		err := service.ResetLocalPlayer(context.Background())
		if err != nil {
			return localPlayerActionMsg{text: "Failed to reset local player", action: localPlayerActionReset, err: err}
		}
		status, statusErr := getLocalPlayerStatus(service)
		if statusErr != nil {
			return localPlayerActionMsg{text: "Reset local player", action: localPlayerActionReset, err: nil}
		}
		return localPlayerActionMsg{text: formatLocalPlayerAction("Reset local player", status), status: status, action: localPlayerActionReset, err: nil}
	}
}

func recoverLocalPlayerCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		if err := service.ResetLocalPlayer(context.Background()); err != nil {
			return localPlayerActionMsg{text: "Failed to reconnect local player after sleep", action: localPlayerActionRecover, err: err}
		}
		if err := service.StartLocalPlayer(context.Background()); err != nil {
			return localPlayerActionMsg{text: "Failed to reconnect local player after sleep", action: localPlayerActionRecover, err: err}
		}

		status, err := getLocalPlayerStatus(service)
		if err != nil {
			return localPlayerActionMsg{text: "Reconnected local player after sleep", action: localPlayerActionRecover}
		}
		return localPlayerActionMsg{
			text:   "Reconnected local player after sleep",
			status: status,
			action: localPlayerActionRecover,
		}
	}
}

func getLocalPlayerStatus(service app.PlayerService) (localPlayerStatus, error) {
	status, err := service.LocalPlayerStatus(context.Background())
	if err != nil {
		return localPlayerStatus{supported: true}, err
	}
	return localPlayerStatus{
		supported:       !status.Unsupported,
		binaryAvailable: status.Binary.Available,
		process:         status.Process.State,
		device:          status.Device.Name,
		message:         status.Message.Text,
	}, nil
}

func formatLocalPlayerAction(prefix string, status localPlayerStatus) string {
	suffix := localPlayerSummary(status)
	if suffix == "" {
		return prefix
	}
	return prefix + ". " + suffix
}

func localPlayerSummary(status localPlayerStatus) string {
	if !status.supported {
		return ""
	}

	parts := make([]string, 0, 3)
	state := status.process
	if state == "" {
		if status.binaryAvailable {
			state = "ready"
		} else {
			state = "unavailable"
		}
	}
	parts = append(parts, "Current state: "+state)
	if status.device != "" {
		parts = append(parts, "device "+status.device)
	}
	if status.message != "" {
		parts = append(parts, status.message)
	}
	return joinLocalPlayerSummary(parts)
}

func joinLocalPlayerSummary(parts []string) string {
	filtered := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			filtered = append(filtered, part)
		}
	}
	return strings.Join(filtered, " · ")
}
