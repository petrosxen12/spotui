package ui

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
)

type controlService struct {
	stubPlayerService
	volumes []int
	paused  int
}

func (s *controlService) SetVolume(_ context.Context, percent int) error {
	s.volumes = append(s.volumes, percent)
	return nil
}

func (s *controlService) Pause(context.Context) error {
	s.paused++
	return nil
}

func playingModel(service app.PlayerService) model {
	m := newModel(service)
	m.toggleFocus()
	m.playback = app.PlaybackState{
		IsPlaying: true, ItemName: "Song", Duration: 3 * time.Minute, Progress: time.Minute,
		HasVolume: true, Volume: 50, Device: app.Device{ID: "d", Name: "Desk"},
	}
	return m
}

func press(m model, key string) (model, tea.Cmd) {
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	switch key {
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case "shift+tab":
		msg = tea.KeyMsg{Type: tea.KeyShiftTab}
	case " ":
		msg = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}
	}
	updated, cmd := m.Update(msg)
	return updated.(model), cmd
}

func TestVolumeBurstSendsOnlyFinalValue(t *testing.T) {
	service := &controlService{}
	m := playingModel(service)
	var cmds []tea.Cmd
	for range 3 {
		var cmd tea.Cmd
		m, cmd = press(m, "+")
		cmds = append(cmds, cmd)
	}
	if m.playback.Volume != 65 {
		t.Fatalf("displayed volume = %d, want 65 immediately", m.playback.Volume)
	}
	for _, cmd := range cmds {
		if _, run := m.Update(cmd()); run != nil {
			run()
		}
	}
	if len(service.volumes) != 1 || service.volumes[0] != 65 {
		t.Fatalf("volume requests = %v, want [65]", service.volumes)
	}
}

func TestStalePollDoesNotUndoPendingControl(t *testing.T) {
	service := &controlService{}
	m, cmd := press(playingModel(service), " ")
	stale := playbackMsg{state: app.PlaybackState{IsPlaying: true}}

	updated, _ := m.Update(stale)
	if updated.(model).playback.IsPlaying {
		t.Fatal("a poll from before the pause switched back to playing")
	}
	updated, _ = updated.(model).Update(cmd())
	updated, _ = updated.(model).Update(stale)
	if !updated.(model).playback.IsPlaying {
		t.Fatal("polls are still overridden after the control finished")
	}
	if service.paused != 1 {
		t.Fatalf("pause calls = %d, want 1", service.paused)
	}
}

func TestSpaceControlsPlaybackOnlyWhenSearchIsEmpty(t *testing.T) {
	m := playingModel(&controlService{})
	m.toggleFocus()
	m, _ = press(m, " ")
	if m.playback.IsPlaying || m.input.Value() != "" {
		t.Fatal("space in an empty search box should pause")
	}
	m.input.SetValue("daft")
	m, _ = press(m, " ")
	if m.input.Value() != "daft " {
		t.Fatalf("input = %q, want a typed space", m.input.Value())
	}
}

func TestProgressAdvancesBetweenPollsAndStopsAtTheEnd(t *testing.T) {
	m := playingModel(&controlService{})
	m.progressSyncedAt = time.Now().Add(-5 * time.Second)
	if got := m.currentProgress().Round(time.Second); got != 65*time.Second {
		t.Fatalf("progress = %v, want 1m5s", got)
	}
	m.progressSyncedAt = time.Now().Add(-time.Hour)
	if got := m.currentProgress(); got != 3*time.Minute {
		t.Fatalf("progress = %v, want it capped at the duration", got)
	}
	m.playback.IsPlaying = false
	if got := m.currentProgress(); got != time.Minute {
		t.Fatalf("paused progress = %v, want 1m", got)
	}
}

func TestSeekClampsToTrack(t *testing.T) {
	m := playingModel(&controlService{})
	m.playback.Progress = 3 * time.Second
	m, _ = press(m, "left")
	if m.playback.Progress != 0 {
		t.Fatalf("progress = %v, want 0", m.playback.Progress)
	}
	m.seekTo(time.Hour)
	if m.playback.Progress != 3*time.Minute-time.Second {
		t.Fatalf("progress = %v, want just before the end", m.playback.Progress)
	}
}

func TestArrowsMoveBetweenSearchAndResults(t *testing.T) {
	m := newModel(stubPlayerService{})
	updated, _ := m.Update(searchMsg{query: "x", results: app.Results{Tracks: []app.SearchItem{{Name: "One", URI: "1"}, {Name: "Two", URI: "2"}}}})
	m = updated.(model)
	m.width, m.height = 100, 30
	m.resize()

	m, _ = press(m, "down")
	if m.inputFocused {
		t.Fatal("down did not move to the results")
	}
	m, _ = press(m, "down")
	m, _ = press(m, "up")
	if m.inputFocused {
		t.Fatal("up left the results before reaching the top")
	}
	m, _ = press(m, "up")
	if !m.inputFocused {
		t.Fatal("up from the first result did not return to search")
	}
}

func TestShiftTabCyclesSuggestionsBackwards(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.input.SetValue("/")
	m.refreshSuggestions()
	m, _ = press(m, "shift+tab")
	if m.suggestionIndex != len(m.suggestions)-1 {
		t.Fatalf("index = %d, want the last suggestion", m.suggestionIndex)
	}
}

func TestParseControlArguments(t *testing.T) {
	for arg, want := range map[string]int{"30": 30, "+10": 60, "-60": 0, "150": 100, "20%": 20} {
		if got, err := parseVolume(arg, 50); err != nil || got != want {
			t.Errorf("parseVolume(%q) = %d, %v; want %d", arg, got, err, want)
		}
	}
	for arg, want := range map[string]time.Duration{"1:30": 90 * time.Second, "45": 45 * time.Second, "+10": 70 * time.Second, "-0:10": 50 * time.Second} {
		if got, err := parseSeek(arg, time.Minute); err != nil || got != want {
			t.Errorf("parseSeek(%q) = %v, %v; want %v", arg, got, err, want)
		}
	}
	for _, arg := range []string{"", "abc", "1:75", "1:-5"} {
		if _, err := parseSeek(arg, 0); err == nil {
			t.Errorf("parseSeek(%q) accepted an invalid position", arg)
		}
	}
}

func TestVolumeDialFillsWithVolume(t *testing.T) {
	for volume, want := range map[int]string{0: "○", 5: "◔", 25: "◔", 50: "◑", 75: "◕", 95: "◕", 100: "●"} {
		if got := volumeDial(volume); got != want {
			t.Errorf("volumeDial(%d) = %s, want %s", volume, got, want)
		}
	}
}
