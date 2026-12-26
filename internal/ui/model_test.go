package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/spoterr"
)

func TestQTypesInSearchAndQuitsFromResults(t *testing.T) {
	q := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}
	m := newModel(stubPlayerService{})

	updated, _ := m.Update(q)
	if got := updated.(model).input.Value(); got != "q" {
		t.Fatalf("input = %q, want q", got)
	}

	m.toggleFocus()
	_, cmd := m.Update(q)
	if cmd == nil {
		t.Fatal("q did not quit from the results list")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q did not quit from the results list")
	}
}

func TestOnlyNewestPollTimerIsHonored(t *testing.T) {
	m := newModel(stubPlayerService{})
	for range 3 { // a scheduled poll plus two user actions
		updated, _ := m.Update(playbackMsg{})
		m = updated.(model)
		updated, _ = m.Update(localPlayerStatusMsg{})
		m = updated.(model)
	}

	for generation := 1; generation <= 3; generation++ {
		_, playback := m.Update(pollTickMsg{at: time.Now(), generation: generation})
		_, local := m.Update(localPlayerPollTickMsg{generation: generation})
		if want := generation == 3; (playback != nil) != want || (local != nil) != want {
			t.Errorf("generation %d: polled playback=%v local=%v, want %v", generation, playback != nil, local != nil, want)
		}
	}
}

func TestSlowRequestIsNotMistakenForSleep(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.pollEvery = playbackPollActive
	m.localPlayer = localPlayerStatus{supported: true, process: "running", device: "spotui"}
	local := app.PlaybackState{IsPlaying: true, Device: app.Device{ID: "1", Name: "spotui"}}

	m.lastPlaybackPollAt = time.Now().Add(-20 * time.Second).Round(0)
	updated, _ := m.Update(playbackMsg{state: local})
	m = updated.(model)
	next := m.lastPlaybackPollAt.Add(playbackPollActive)
	updated, _ = m.Update(pollTickMsg{at: next, generation: m.pollGeneration})
	if updated.(model).localPlayerRecovering {
		t.Fatal("slow request triggered local-player recovery")
	}

	if !m.shouldRecoverLocalPlayer(time.Hour) {
		t.Fatal("real sleep did not trigger recovery")
	}
	m.playback.Device = app.Device{ID: "2", Name: "Phone"}
	if m.shouldRecoverLocalPlayer(time.Hour) {
		t.Fatal("recovery would take playback away from another device")
	}
}

func TestPollRecoveryClearsPollErrorsButKeepsActionErrors(t *testing.T) {
	m := newModel(stubPlayerService{})
	updated, _ := m.Update(playbackMsg{err: spoterr.New(spoterr.KindNetworkFailure, "offline")})
	updated, _ = updated.(model).Update(playbackMsg{})
	m = updated.(model)
	if m.currentBanner() != "" || m.currentLastAction() != "" {
		t.Fatalf("stale poll error remains: banner=%q action=%q", m.currentBanner(), m.currentLastAction())
	}

	updated, _ = m.Update(actionMsg{err: errors.New("cannot skip")})
	updated, _ = updated.(model).Update(playbackMsg{})
	m = updated.(model)
	if m.currentBanner() != "cannot skip" {
		t.Fatalf("banner = %q, want the action error kept", m.currentBanner())
	}
	m.bannerUntil = time.Now().Add(-time.Second)
	if m.currentBanner() != "" {
		t.Fatal("action error never expires")
	}
}

func TestRetryAfterIsNeverShortened(t *testing.T) {
	err := spoterr.WithRetryAfter(spoterr.New(spoterr.KindRateLimited, "slow down"), time.Hour)
	if got := nextPollIntervalForError(err, 1); got != time.Hour {
		t.Fatalf("interval = %v, want 1h", got)
	}
}

func TestHighlightedSuggestionStaysVisible(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.width, m.height = 100, 30
	m.input.SetValue("/")
	m.refreshSuggestions()
	for range m.suggestions {
		if view := m.suggestionsView(m.layoutMetrics()); !strings.Contains(view, "› "+m.suggestions[m.suggestionIndex].value) {
			t.Fatalf("suggestion %d is highlighted off screen:\n%s", m.suggestionIndex, view)
		}
		m.cycleSuggestion(1)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	results := app.Results{}
	for i := range 5 {
		results.Tracks = append(results.Tracks, app.SearchItem{Name: fmt.Sprint("Track ", i), URI: "t"})
		results.Playlists = append(results.Playlists, app.SearchItem{Name: fmt.Sprint("Playlist ", i), URI: "p"})
	}
	for _, size := range [][2]int{{144, 40}, {100, 30}, {80, 24}, {80, 16}, {60, 14}, {40, 12}, {40, 9}, {20, 8}} {
		for _, input := range []string{"", "/", "/a long command that does not fit in a narrow terminal"} {
			m := newModel(stubPlayerService{})
			updated, _ := m.Update(searchMsg{query: "x", results: results})
			m = updated.(model)
			m.playback = app.PlaybackState{IsPlaying: true, ItemName: "A fairly long track name", ArtistName: "Artist", Duration: time.Minute, Device: app.Device{ID: "d", Name: "Desk"}}
			m.width, m.height = size[0], size[1]
			m.input.SetValue(input)
			m.refreshSuggestions()
			view := m.View()
			if w, h := lipgloss.Width(view), lipgloss.Height(view); w > size[0] || h > size[1] {
				t.Errorf("input %q at %v rendered %dx%d", input, size, w, h)
			}
			if m.suggestionsOpen && !strings.Contains(view, "› /") {
				t.Errorf("input %q at %v hides the command line:\n%s", input, size, view)
			}
		}
	}
}
