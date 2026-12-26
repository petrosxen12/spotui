package ui

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
)

type browseService struct {
	stubPlayerService
	browsed []app.BrowseRequest
	played  []app.PlayRequest
	queued  []string
}

func (s *browseService) Browse(_ context.Context, request app.BrowseRequest) (app.BrowsePage, error) {
	s.browsed = append(s.browsed, request)
	if request.Kind == app.BrowsePlaylists {
		return app.BrowsePage{Items: []app.SearchItem{{Name: "Mix", URI: "spotify:playlist:mix", Kind: "playlist"}}}, nil
	}
	page := app.BrowsePage{}
	for i := range 20 {
		n := request.Offset + i
		page.Items = append(page.Items, app.SearchItem{Name: fmt.Sprint("Track ", n), URI: fmt.Sprint("t", n), Kind: "track"})
	}
	if request.Offset == 0 {
		page.NextOffset = 20
	}
	return page, nil
}

func (s *browseService) Play(_ context.Context, request app.PlayRequest) error {
	s.played = append(s.played, request)
	return nil
}

func (s *browseService) AddToQueue(_ context.Context, uri string) error {
	s.queued = append(s.queued, uri)
	return nil
}

func browseModel(service app.PlayerService, kind app.BrowseKind) model {
	m := newModel(service)
	m.width, m.height = 100, 30
	m.resize()
	updated, _ := m.Update(m.browseLibrary(kind)())
	m = updated.(model)
	if m.inputFocused {
		m.toggleFocus()
	}
	return m
}

func TestOpenPlaylistPlayFromTrackAndGoBack(t *testing.T) {
	service := &browseService{}
	m := browseModel(service, app.BrowsePlaylists)

	m, cmd := press(m, "o")
	updated, _ := m.Update(cmd())
	m = updated.(model)
	if m.browse.title != "Mix" || m.resultCount != 20 {
		t.Fatalf("opened %q with %d items, want Mix with 20", m.browse.title, m.resultCount)
	}

	m, _ = press(m, "down")
	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(model)
	cmd()
	if want := (app.PlayRequest{ContextURI: "spotify:playlist:mix", TrackURI: "t1"}); !reflect.DeepEqual(service.played[0], want) {
		t.Fatalf("played %+v, want %+v", service.played[0], want)
	}

	_, cmd = press(m, "a")
	cmd()
	if len(service.queued) != 1 || service.queued[0] != "t1" {
		t.Fatalf("queued = %v, want [t1]", service.queued)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(model)
	if m.browse.title != "Your playlists" || m.inputFocused {
		t.Fatalf("back shows %q (input focused %v), want the focused playlist list", m.browse.title, m.inputFocused)
	}
}

func TestLikedSongsContinueAfterSelectedTrack(t *testing.T) {
	service := &browseService{}
	m := browseModel(service, app.BrowseLiked)
	m.list.Select(17)
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	cmd()
	if want := []string{"t17", "t18", "t19"}; !reflect.DeepEqual(service.played[0].TrackURIs, want) {
		t.Fatalf("played %v, want %v", service.played[0].TrackURIs, want)
	}
}

func TestListingLoadsNextPageOnceNearTheEnd(t *testing.T) {
	service := &browseService{}
	m := browseModel(service, app.BrowseLiked)
	if m.loadMore() != nil {
		t.Fatal("loaded more while still at the top")
	}
	m.list.Select(12)
	load := m.loadMore()
	if load == nil || m.loadMore() != nil {
		t.Fatal("want exactly one request for the next page")
	}
	msg := load()
	updated, _ := m.Update(msg)
	updated, _ = updated.(model).Update(msg) // a duplicate reply must not add items twice
	m = updated.(model)
	if m.resultCount != 40 || m.list.Index() != 12 || m.browse.nextOffset != 0 {
		t.Fatalf("count = %d, index = %d, next = %d; want 40, 12, 0", m.resultCount, m.list.Index(), m.browse.nextOffset)
	}
}

func TestLatePageDoesNotReplaceAnotherView(t *testing.T) {
	m := browseModel(&browseService{}, app.BrowseLiked)
	m.list.Select(12)
	late := m.loadMore()()
	updated, _ := m.Update(helpMsg{})
	updated, _ = updated.(model).Update(late)
	if got := updated.(model).listMode; got != listModeHelp {
		t.Fatalf("listMode = %q, want help left alone", got)
	}
}
