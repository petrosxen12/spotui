package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/spoterr"
)

type listMode string

const (
	listModeSearch  listMode = "search"
	listModeDevices listMode = "devices"
	listModeHelp    listMode = "help"
	listModeDetails listMode = "details"
	listModeBrowse  listMode = "browse"
)

// maxViewHistory bounds how far back esc can go.
const maxViewHistory = 50

type model struct {
	service            app.PlayerService
	list               list.Model
	input              textinput.Model
	width              int
	height             int
	inputFocused       bool
	connectionStatus   string
	bannerText         string
	bannerIsError      bool
	bannerFromPoll     bool
	bannerUntil        time.Time
	connected          bool
	connectionRetryAt  time.Time
	lastAction         string
	lastActionErr      bool
	query              string
	lastResults        app.Results
	listMode           listMode
	playback           app.PlaybackState
	progressSyncedAt   time.Time
	pending            pendingControls
	controlSequence    int
	controlTokens      map[string]int
	pollEvery          time.Duration
	resultCount        int
	suggestions        []suggestion
	suggestionIndex    int
	suggestionsOpen    bool
	accentColor        string
	accentColorCache   map[string]string
	accentColorPending string
	deviceCache        []app.Device
	deviceCacheReady   bool
	deviceCacheBusy    bool
	localPlayer        localPlayerStatus
	browse             browseState
	viewHistory        []viewState
	pollFailures       int
	// Actions refresh playback immediately, on top of the scheduled poll. Each completed
	// refresh starts a new generation so only the newest timer survives; otherwise every
	// action would leave another polling loop running.
	pollGeneration            int
	localPlayerPollGeneration int
	lastPlaybackPollAt        time.Time
	localPlayerStoppedByUser  bool
	localPlayerRecovering     bool
	lastActionUntil           time.Time
	bootFrames                int
	bootAnimationDone         bool
}

type viewState struct {
	browse          browseState
	listIndex       int
	listItems       []list.Item
	listMode        listMode
	query           string
	lastResults     app.Results
	resultCount     int
	inputValue      string
	lastAction      string
	lastActionErr   bool
	lastActionUntil time.Time
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		tea.SetWindowTitle(playbackWindowTitle(m.playback)),
		textinput.Blink,
		checkConnectionCmd(m.service),
		fetchPlaybackCmd(m.service),
		fetchLocalPlayerStatusCmd(m.service),
		bootAnimationCmd(),
		progressTickCmd(),
	)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "tab":
			if m.inputFocused && m.suggestionsOpen {
				m.cycleSuggestion(1)
				return m, nil
			}
			m.toggleFocus()
			if m.inputFocused {
				return m, m.refreshSuggestions()
			}
			return m, nil
		}

		if m.inputFocused {
			switch msg.String() {
			case "shift+tab", "up":
				if m.suggestionsOpen {
					m.cycleSuggestion(-1)
					return m, nil
				}
			case "down":
				if m.suggestionsOpen {
					m.cycleSuggestion(1)
				} else if len(m.list.Items()) > 0 {
					m.toggleFocus()
				}
				return m, nil
			case " ":
				if m.input.Value() == "" {
					return m, m.togglePlayback()
				}
			case "?":
				if m.input.Value() == "" {
					return m, showHelpCmd
				}
			case "esc":
				if m.suggestionsOpen {
					m.closeSuggestions()
					return m, nil
				}
				if m.popViewState() {
					return m, nil
				}
				m.input.SetValue("")
				m.closeSuggestions()
				return m, nil
			case "right", "ctrl+space", "ctrl+@":
				if m.suggestionsOpen {
					m.acceptSuggestion()
					return m, nil
				}
			case "enter":
				return m, m.submitInput()
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			refreshCmd := m.refreshSuggestions()
			return m, tea.Batch(cmd, refreshCmd)
		}

		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "?":
			return m, showHelpCmd
		case "shift+tab":
			m.toggleFocus()
			return m, m.refreshSuggestions()
		case "esc":
			if m.popViewState() {
				return m, nil
			}
			m.toggleFocus()
			m.input.SetValue("")
			return m, nil
		case "enter":
			switch selected := m.list.SelectedItem().(type) {
			case resultItem:
				return m, m.playSelected(selected)
			case deviceItem:
				m.setLastAction(fmt.Sprintf("Selecting device: %s", selected.title), false)
				return m, selectDeviceByIDCmd(m.service, selected.id, selected.title)
			}
			return m, nil
		case "/":
			m.toggleFocus()
			m.input.SetValue("/")
			return m, m.refreshSuggestions()
		}

		if cmd, handled := m.handlePlaybackKey(msg.String()); handled {
			return m, cmd
		}

		index := m.list.Index()
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		if msg.String() == "up" && m.list.Index() == index {
			m.toggleFocus()
			return m, m.refreshSuggestions()
		}
		return m, tea.Batch(cmd, m.loadMore())
	case browseMsg:
		return m, m.applyBrowse(msg)
	case connectionMsg:
		if msg.err != nil {
			m.connected = false
			m.connectionRetryAt = time.Now().Add(maxDuration(connectionRetryInterval, spoterr.RetryAfter(msg.err)))
			m.connectionStatus = msg.err.Error()
			m.showPollBanner(msg.err)
			return m, nil
		}
		m.connected = true
		if msg.user.DisplayName != "" {
			m.connectionStatus = fmt.Sprintf("Connected as %s (%s)", msg.user.DisplayName, msg.user.ID)
		} else {
			m.connectionStatus = fmt.Sprintf("Connected as %s", msg.user.ID)
		}
		m.clearPollBanner()
		return m, nil
	case searchMsg:
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, nil
		}
		m.pushViewState()
		m.query = msg.query
		m.lastResults = msg.results
		m.listMode = listModeSearch
		m.list.SetItems(itemsFromResults(msg.results))
		selectFirstResult(&m.list)
		m.resultCount = len(m.lastPlayableItems())
		actionCmd := m.setLastAction(fmt.Sprintf("Loaded %d results for %q", m.resultCount, msg.query), false)
		m.clearBanner()
		return m, actionCmd
	case devicesMsg:
		m.deviceCacheBusy = false
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, nil
		}
		m.storeDeviceCache(msg.devices)
		if msg.pushHistory {
			m.pushViewState()
		}
		m.listMode = listModeDevices
		m.list.SetItems(itemsFromDevices(msg.devices))
		m.list.Select(0)
		m.resultCount = len(msg.devices)
		actionCmd := m.setLastAction(fmt.Sprintf("Loaded %d devices", len(msg.devices)), false)
		m.clearBanner()
		return m, actionCmd
	case deviceSelectedMsg:
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, nil
		}
		actionCmd := m.setLastAction(fmt.Sprintf("Selected device: %s", msg.device.Name), false)
		m.clearBanner()
		return m, tea.Batch(fetchDevicesCmd(m.service, false), actionCmd)
	case deviceCacheMsg:
		m.deviceCacheBusy = false
		if msg.err != nil {
			return m, nil
		}
		m.storeDeviceCache(msg.devices)
		if !m.inputFocused {
			return m, nil
		}
		return m, m.refreshSuggestions()
	case helpMsg:
		m.pushViewState()
		m.listMode = listModeHelp
		helpItems := make([]list.Item, 0, len(playbackKeys)+len(slashCommands))
		for _, binding := range playbackKeys {
			helpItems = append(helpItems, infoItem{badge: "KEY", title: binding.keys, description: binding.description})
		}
		for _, command := range slashCommands {
			helpItems = append(helpItems, infoItem{
				badge:       "COMMAND",
				title:       command.usage,
				description: command.description,
			})
		}
		m.list.SetItems(helpItems)
		m.list.Select(0)
		m.resultCount = len(helpItems)
		actionCmd := m.setLastAction("Keyboard shortcuts and commands", false)
		m.clearBanner()
		return m, actionCmd
	case trackDetailsMsg:
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, nil
		}
		m.pushViewState()
		m.listMode = listModeDetails
		items := itemsFromTrackDetails(msg.details)
		m.list.SetItems(items)
		m.list.Select(0)
		m.resultCount = len(items)
		actionCmd := m.setLastAction("Current track details", false)
		m.clearBanner()
		return m, actionCmd
	case playbackMsg:
		m.pollGeneration++
		// Time spent waiting on a request is not sleep, so restart the gap clock, unless
		// the wait was too long for the HTTP timeouts to explain.
		now := time.Now().Round(0)
		if now.Sub(m.lastPlaybackPollAt) <= m.pollEvery+maxRequestDuration {
			m.lastPlaybackPollAt = now
		}
		if msg.err == nil {
			previousTitle := playbackWindowTitle(m.playback)
			m.playback = m.pending.apply(msg.state)
			m.progressSyncedAt = time.Now()
			m.pollFailures = 0
			m.pollEvery = nextPollInterval(m.playback)
			m.clearPollBanner()
			var titleCmd tea.Cmd
			if title := playbackWindowTitle(m.playback); title != previousTitle {
				titleCmd = tea.SetWindowTitle(title)
			}
			var connectionCmd tea.Cmd
			if !m.connected && !m.connectionRetryAt.IsZero() && now.After(m.connectionRetryAt) {
				m.connectionRetryAt = time.Time{}
				connectionCmd = checkConnectionCmd(m.service)
			}
			return m, tea.Batch(pollPlaybackCmd(m.pollEvery, m.pollGeneration), m.refreshAccentColor(), titleCmd, connectionCmd)
		} else {
			m.pollFailures++
			m.showPollBanner(msg.err)
			m.pollEvery = nextPollIntervalForError(msg.err, m.pollFailures)
		}
		return m, pollPlaybackCmd(m.pollEvery, m.pollGeneration)
	case bootAnimationMsg:
		if m.bootAnimationDone {
			return m, nil
		}
		m.bootFrames++
		if m.bootFrames >= 5 {
			m.bootAnimationDone = true
			return m, nil
		}
		return m, bootAnimationCmd()
	case localPlayerStatusMsg:
		m.localPlayerPollGeneration++
		if msg.err == nil {
			m.localPlayer = msg.status
		}
		return m, pollLocalPlayerCmd(localPlayerPollInterval, m.localPlayerPollGeneration)
	case localPlayerActionMsg:
		if msg.action == localPlayerActionRecover {
			m.localPlayerRecovering = false
		}
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			if msg.action == localPlayerActionRecover {
				return m, tea.Batch(fetchPlaybackCmd(m.service), fetchLocalPlayerStatusCmd(m.service))
			}
			return m, fetchLocalPlayerStatusCmd(m.service)
		}
		switch msg.action {
		case localPlayerActionStop, localPlayerActionReset:
			m.localPlayerStoppedByUser = true
		case localPlayerActionStart, localPlayerActionUse, localPlayerActionRecover:
			m.localPlayerStoppedByUser = false
		}
		if msg.status.supported {
			m.localPlayer = msg.status
		}
		actionCmd := m.setLastAction(msg.text, false)
		m.clearBanner()
		return m, tea.Batch(actionCmd, fetchPlaybackCmd(m.service), fetchLocalPlayerStatusCmd(m.service))
	case accentColorMsg:
		if m.accentColorPending == msg.albumArtURL {
			m.accentColorPending = ""
		}
		if msg.err != nil {
			return m, nil
		}
		if msg.albumArtURL != "" {
			m.accentColorCache[msg.albumArtURL] = msg.color
			if m.playback.AlbumArtURL == msg.albumArtURL {
				m.accentColor = msg.color
				if m.width > 0 && m.height > 0 {
					m.setResultDelegate(m.layoutMetrics())
				}
			}
		}
		return m, nil
	case actionMsg:
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, nil
		}
		actionCmd := m.setLastAction(msg.text, false)
		m.clearBanner()
		return m, tea.Batch(fetchSettledPlaybackCmd(m.service), actionCmd)
	case debouncedControlMsg:
		if msg.token != m.controlTokens[msg.kind] {
			return m, nil
		}
		return m, runControlCmd(msg.sequence, msg.text, msg.run)
	case controlMsg:
		if msg.sequence == m.controlSequence {
			m.pending = pendingControls{}
		}
		if msg.err != nil {
			m.setLastAction(msg.err.Error(), true)
			m.showBannerForError(msg.err)
			return m, fetchPlaybackCmd(m.service)
		}
		m.setLastAction(msg.text, false)
		m.clearBanner()
		return m, fetchSettledPlaybackCmd(m.service)
	case progressTickMsg:
		return m, progressTickCmd()
	case pollTickMsg:
		if msg.generation != m.pollGeneration {
			return m, nil
		}
		polledAt := msg.at
		if polledAt.IsZero() {
			polledAt = time.Now()
		}
		// Strip Go's monotonic reading: on Linux it may pause during suspend, while
		// the wall clock captures the full sleep/wake gap we need to detect.
		polledAt = polledAt.Round(0)
		gap := polledAt.Sub(m.lastPlaybackPollAt)
		m.lastPlaybackPollAt = polledAt
		if m.shouldRecoverLocalPlayer(gap) {
			m.localPlayerRecovering = true
			return m, recoverLocalPlayerCmd(m.service)
		}
		return m, fetchPlaybackCmd(m.service)
	case localPlayerPollTickMsg:
		if msg.generation != m.localPlayerPollGeneration {
			return m, nil
		}
		return m, fetchLocalPlayerStatusCmd(m.service)
	}

	var cmd tea.Cmd
	if m.inputFocused {
		m.input, cmd = m.input.Update(msg)
	} else {
		m.list, cmd = m.list.Update(msg)
	}
	return m, cmd
}

func showHelpCmd() tea.Msg { return helpMsg{} }

func (m model) shouldRecoverLocalPlayer(pollGap time.Duration) bool {
	if m.pollEvery <= 0 || pollGap <= maxDuration(3*m.pollEvery, minSleepGap) || m.localPlayerStoppedByUser || m.localPlayerRecovering {
		return false
	}
	// Recovery restarts spotifyd and moves playback to it, so leave other devices alone.
	if m.playback.Device.ID == "" && m.playback.Device.Name == "" {
		return strings.EqualFold(m.localPlayer.process, "running")
	}
	return m.localPlayer.device != "" && strings.EqualFold(m.playback.Device.Name, m.localPlayer.device)
}

func (m *model) showBannerForError(err error) {
	if err == nil {
		return
	}
	m.bannerText = spoterr.BannerMessage(err)
	m.bannerIsError = true
	m.bannerFromPoll = false
	m.bannerUntil = time.Now().Add(errorDisplayDuration)
}

// showPollBanner reports a background failure. It stays up until a refresh succeeds.
func (m *model) showPollBanner(err error) {
	m.showBannerForError(err)
	m.bannerFromPoll = true
	m.bannerUntil = time.Time{}
}

// clearPollBanner drops a background failure without hiding the result of a user action.
func (m *model) clearPollBanner() {
	if m.bannerFromPoll {
		m.clearBanner()
	}
}

func (m model) currentBanner() string {
	if !m.bannerUntil.IsZero() && time.Now().After(m.bannerUntil) {
		return ""
	}
	return m.bannerText
}

func (m *model) clearBanner() {
	m.bannerText = ""
	m.bannerIsError = false
	m.bannerFromPoll = false
	m.bannerUntil = time.Time{}
}

func (m *model) setLastAction(text string, isErr bool) tea.Cmd {
	m.lastAction = text
	m.lastActionErr = isErr
	switch {
	case text == "":
		m.lastActionUntil = time.Time{}
	case isErr:
		m.lastActionUntil = time.Now().Add(errorDisplayDuration)
	default:
		m.lastActionUntil = time.Now().Add(5 * time.Second)
	}
	return nil
}

func (m model) currentLastAction() string {
	if m.lastAction == "" {
		return ""
	}
	if m.lastActionUntil.IsZero() || time.Now().Before(m.lastActionUntil) {
		return m.lastAction
	}
	return ""
}

func (m *model) toggleFocus() {
	m.inputFocused = !m.inputFocused
	if m.inputFocused {
		m.input.Focus()
		return
	}
	m.input.Blur()
	m.closeSuggestions()
}

func (m *model) submitInput() tea.Cmd {
	value := strings.TrimSpace(m.input.Value())
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "/") && m.suggestionsOpen && !m.hasExactCommand(value) {
		m.acceptSuggestion()
		return nil
	}
	m.input.SetValue("")
	actionCmd := m.setLastAction(fmt.Sprintf("Running %q...", value), false)
	if strings.HasPrefix(value, "/") {
		m.closeSuggestions()
		return tea.Batch(actionCmd, m.runSlashCommand(value))
	}
	return tea.Batch(actionCmd, searchCmd(m.service, value))
}

func (m *model) storeDeviceCache(devices []app.Device) {
	m.deviceCache = append(m.deviceCache[:0], devices...)
	m.deviceCacheReady = true
}

func (m *model) pushViewState() {
	if len(m.viewHistory) == maxViewHistory {
		m.viewHistory = m.viewHistory[1:]
	}
	snapshot := viewState{
		browse:          m.browse,
		listIndex:       m.list.Index(),
		listItems:       append([]list.Item(nil), m.list.Items()...),
		listMode:        m.listMode,
		query:           m.query,
		lastResults:     m.lastResults,
		resultCount:     m.resultCount,
		inputValue:      m.input.Value(),
		lastAction:      m.lastAction,
		lastActionErr:   m.lastActionErr,
		lastActionUntil: m.lastActionUntil,
	}
	m.viewHistory = append(m.viewHistory, snapshot)
}

func (m *model) popViewState() bool {
	if len(m.viewHistory) == 0 {
		m.listMode = listModeSearch
		m.query = ""
		m.lastResults = app.Results{}
		m.resultCount = 0
		m.list.SetItems(nil)
		m.list.Select(0)
		m.input.SetValue("")
		m.inputFocused = true
		m.input.Focus()
		m.closeSuggestions()
		return false
	}

	idx := len(m.viewHistory) - 1
	snapshot := m.viewHistory[idx]
	m.viewHistory = m.viewHistory[:idx]

	m.listMode = snapshot.listMode
	m.query = snapshot.query
	m.lastResults = snapshot.lastResults
	m.resultCount = snapshot.resultCount
	m.list.SetItems(snapshot.listItems)
	m.browse = snapshot.browse
	m.browse.loading = false
	m.list.Select(snapshot.listIndex)
	m.input.SetValue(snapshot.inputValue)
	m.lastAction = snapshot.lastAction
	m.lastActionErr = snapshot.lastActionErr
	m.lastActionUntil = snapshot.lastActionUntil
	if len(snapshot.listItems) == 0 {
		m.inputFocused = true
		m.input.Focus()
	}
	m.closeSuggestions()
	return true
}
