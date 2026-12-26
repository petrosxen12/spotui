package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/petrosxen12/spotui/internal/app"
)

const (
	volumeStep = 5
	seekStep   = 10 * time.Second
	// controlDebounce collapses a burst of key presses into one request.
	controlDebounce = 250 * time.Millisecond
	// controlSettleDelay gives Spotify time to report the state a command just set.
	controlSettleDelay = 400 * time.Millisecond
)

type keyBinding struct {
	keys        string
	description string
}

// playbackKeys documents the shortcuts handled by handlePlaybackKey.
var playbackKeys = []keyBinding{
	{"space", "play or pause (also from an empty search box)"},
	{"n / p", "next or previous track"},
	{"← / →", "seek 10 seconds back or forward"},
	{"- / +", "volume down or up"},
	{"s", "toggle shuffle"},
	{"r", "cycle repeat: off, all, one"},
	{"l", "like or unlike the current track"},
	{"enter", "play the selected item"},
	{"o", "open the selected playlist, album, or artist"},
	{"a", "add the selected track to the queue"},
	{"d", "show devices"},
	{"/", "type a command"},
	{"tab", "switch between search and results"},
	{"esc", "go back"},
	{"?", "show this help"},
	{"q", "quit"},
}

// pendingControls holds values the user just set. Polls started before Spotify applied
// them would otherwise make the interface flicker back to the old state.
type pendingControls struct {
	playing *bool
	volume  *int
	shuffle *bool
	repeat  *app.RepeatMode
	seek    *time.Duration
	seekAt  time.Time
}

func (p pendingControls) apply(state app.PlaybackState) app.PlaybackState {
	if p.playing != nil {
		state.IsPlaying = *p.playing
	}
	if p.volume != nil {
		state.Volume = *p.volume
	}
	if p.shuffle != nil {
		state.Shuffle = *p.shuffle
	}
	if p.repeat != nil {
		state.Repeat = *p.repeat
	}
	if p.seek != nil {
		state.Progress = *p.seek
		if state.IsPlaying {
			state.Progress += time.Since(p.seekAt)
		}
	}
	return state
}

type controlRun func(context.Context) error

// controlMsg reports a finished control; sequence tells whether it is still the latest.
type controlMsg struct {
	sequence int
	text     string
	err      error
}

type debouncedControlMsg struct {
	kind     string
	token    int
	sequence int
	text     string
	run      controlRun
}

type progressTickMsg struct{}

func progressTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return progressTickMsg{} })
}

func (m *model) control(text string, run controlRun) tea.Cmd {
	m.controlSequence++
	return runControlCmd(m.controlSequence, text, run)
}

func runControlCmd(sequence int, text string, run controlRun) tea.Cmd {
	return func() tea.Msg {
		return controlMsg{sequence: sequence, text: text, err: run(context.Background())}
	}
}

func (m *model) debouncedControl(kind string, text string, run controlRun) tea.Cmd {
	m.controlSequence++
	m.controlTokens[kind]++
	msg := debouncedControlMsg{kind: kind, token: m.controlTokens[kind], sequence: m.controlSequence, text: text, run: run}
	return tea.Tick(controlDebounce, func(time.Time) tea.Msg { return msg })
}

func (m *model) handlePlaybackKey(key string) (tea.Cmd, bool) {
	switch key {
	case " ":
		return m.togglePlayback(), true
	case "n":
		return m.next(), true
	case "p":
		return m.previous(), true
	case "left":
		return m.seekTo(m.currentProgress() - seekStep), true
	case "right":
		return m.seekTo(m.currentProgress() + seekStep), true
	case "-", "_":
		return m.setVolume(m.playback.Volume - volumeStep), true
	case "+", "=":
		return m.setVolume(m.playback.Volume + volumeStep), true
	case "s":
		return m.setShuffle(!m.playback.Shuffle), true
	case "r":
		return m.setRepeat(m.playback.Repeat.Next()), true
	case "l":
		return toggleLikeCmd(m.service), true
	case "d":
		return fetchDevicesCmd(m.service, true), true
	case "o":
		return m.openSelection(), true
	case "a":
		return m.queueSelection(), true
	}
	return nil, false
}

func (m *model) togglePlayback() tea.Cmd {
	return m.setPlaying(!m.playback.IsPlaying)
}

func (m *model) setPlaying(playing bool) tea.Cmd {
	m.playback.Progress = m.currentProgress()
	m.progressSyncedAt = time.Now()
	m.playback.IsPlaying = playing
	m.pending.playing = &playing
	if playing {
		return m.control("Resumed playback", m.service.Resume)
	}
	return m.control("Paused playback", m.service.Pause)
}

func (m *model) next() tea.Cmd     { return m.control("Skipped to next item", m.service.Next) }
func (m *model) previous() tea.Cmd { return m.control("Returned to previous item", m.service.Prev) }

func (m *model) setVolume(percent int) tea.Cmd {
	if !m.playback.HasVolume {
		return func() tea.Msg { return actionMsg{err: fmt.Errorf("this device does not support volume control")} }
	}
	percent = clampInt(percent, 0, 100)
	m.playback.Volume = percent
	m.pending.volume = &percent
	service := m.service
	return m.debouncedControl("volume", fmt.Sprintf("Volume %d%%", percent), func(ctx context.Context) error {
		return service.SetVolume(ctx, percent)
	})
}

func (m *model) seekTo(position time.Duration) tea.Cmd {
	if m.playback.Duration <= 0 {
		return nil
	}
	// Seeking to the very end makes Spotify skip to the next track.
	position = max(0, min(position, m.playback.Duration-time.Second))
	m.playback.Progress = position
	m.progressSyncedAt = time.Now()
	m.pending.seek, m.pending.seekAt = &position, m.progressSyncedAt
	service := m.service
	return m.debouncedControl("seek", "Moved to "+formatDuration(position), func(ctx context.Context) error {
		return service.Seek(ctx, position)
	})
}

func (m *model) setShuffle(enabled bool) tea.Cmd {
	m.playback.Shuffle = enabled
	m.pending.shuffle = &enabled
	service := m.service
	return m.control("Shuffle "+onOff(enabled), func(ctx context.Context) error { return service.SetShuffle(ctx, enabled) })
}

func (m *model) setRepeat(mode app.RepeatMode) tea.Cmd {
	m.playback.Repeat = mode
	m.pending.repeat = &mode
	service := m.service
	return m.control(repeatLabel(mode), func(ctx context.Context) error { return service.SetRepeat(ctx, mode) })
}

// currentProgress estimates the position between polls so the bar advances smoothly.
func (m model) currentProgress() time.Duration {
	progress := m.playback.Progress
	if m.playback.IsPlaying && !m.progressSyncedAt.IsZero() {
		progress += time.Since(m.progressSyncedAt)
	}
	if m.playback.Duration > 0 && progress > m.playback.Duration {
		return m.playback.Duration
	}
	return progress
}

func (m model) playbackModes() []string {
	if m.playback.Device.ID == "" {
		return nil
	}
	modes := make([]string, 0, 3)
	if m.playback.HasVolume {
		modes = append(modes, fmt.Sprintf("vol %s %d%%",
			lipgloss.NewStyle().Foreground(lipgloss.Color(m.vividAccentColor())).Render(volumeDial(m.playback.Volume)),
			m.playback.Volume))
	}
	if m.playback.Shuffle {
		modes = append(modes, "shuffle")
	}
	switch m.playback.Repeat {
	case app.RepeatContext:
		modes = append(modes, "repeat all")
	case app.RepeatTrack:
		modes = append(modes, "repeat one")
	}
	return modes
}

// volumeDial draws the volume as a circle that fills up. It is only full at 100 and only
// empty at 0. There is no half step: many terminal fonts, including the one built into
// Ghostty, lack ◑, and a failed font lookup can blank the whole status row.
func volumeDial(percent int) string {
	switch {
	case percent <= 0:
		return "○"
	case percent < 50:
		return "◔"
	case percent < 100:
		return "◕"
	default:
		return "●"
	}
}

func repeatLabel(mode app.RepeatMode) string {
	switch mode {
	case app.RepeatContext:
		return "Repeat all"
	case app.RepeatTrack:
		return "Repeat one"
	default:
		return "Repeat off"
	}
}

func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

// parseVolume accepts an absolute percentage, or a signed change such as +10.
func parseVolume(arg string, current int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSuffix(arg, "%"))
	if err != nil {
		return 0, fmt.Errorf("usage: /volume <0-100|+n|-n>")
	}
	if strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "-") {
		value += current
	}
	return clampInt(value, 0, 100), nil
}

// parseSeek accepts m:ss or seconds, optionally signed to move relative to current.
func parseSeek(arg string, current time.Duration) (time.Duration, error) {
	position, err := app.ParsePosition(strings.TrimLeft(arg, "+-"))
	if err != nil {
		return 0, err
	}
	switch {
	case strings.HasPrefix(arg, "+"):
		return current + position, nil
	case strings.HasPrefix(arg, "-"):
		return current - position, nil
	default:
		return position, nil
	}
}
