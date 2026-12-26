package ui

import (
	"context"
	"errors"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
)

const (
	playbackPollActive      = 3 * time.Second
	playbackPollIdle        = 4 * time.Second
	playbackPollNoDevice    = 6 * time.Second
	localPlayerPollInterval = 30 * time.Second
	connectionRetryInterval = 30 * time.Second
	errorDisplayDuration    = 10 * time.Second
	// maxRequestDuration covers a playback refresh: a token refresh plus two API calls,
	// each with a 15 second timeout.
	maxRequestDuration = 45 * time.Second
	// minSleepGap keeps brief stalls from being mistaken for the machine sleeping.
	minSleepGap = 10 * time.Second
)

func Run(service app.PlayerService) error {
	m := newModel(service)
	program := tea.NewProgram(m, tea.WithAltScreen())
	_, runErr := program.Run()
	stopErr := stopManagedLocalPlayer(service)
	if runErr != nil {
		return errors.Join(runErr, stopErr)
	}
	return stopErr
}

func stopManagedLocalPlayer(service app.PlayerService) error {
	if service == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return service.StopLocalPlayer(ctx)
}

func newModel(service app.PlayerService) model {
	results := list.New([]list.Item{}, resultDelegate{}, 0, 0)
	results.Title = ""
	results.SetShowTitle(false)
	results.SetShowStatusBar(false)
	results.SetShowPagination(false)
	results.SetShowHelp(false)
	results.SetFilteringEnabled(false)
	results.DisableQuitKeybindings()

	input := textinput.New()
	input.Placeholder = "search or /"
	input.Prompt = "› "
	input.Cursor.SetMode(cursor.CursorBlink)
	input.Focus()
	input.CharLimit = 256

	return model{
		service:            service,
		list:               results,
		input:              input,
		inputFocused:       true,
		connectionStatus:   "Connecting to Spotify...",
		listMode:           listModeSearch,
		pollEvery:          playbackPollIdle,
		lastPlaybackPollAt: time.Now().Round(0),
		accentColorCache:   make(map[string]string),
		controlTokens:      make(map[string]int),
	}
}
