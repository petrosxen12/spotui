package ui

import (
	"context"
	"fmt"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
)

const (
	// loadMoreThreshold is how close to the end of a listing the next page is requested.
	loadMoreThreshold = 10
	// maxPlayTracks bounds the tracks sent when playing a listing Spotify has no context for.
	maxPlayTracks = 50
)

// browseState describes the listing on screen when listMode is listModeBrowse.
type browseState struct {
	title      string
	request    app.BrowseRequest
	nextOffset int
	loading    bool
}

type browseMsg struct {
	title   string
	request app.BrowseRequest
	page    app.BrowsePage
	err     error
}

var libraryTitles = map[app.BrowseKind]string{
	app.BrowseLiked:     "Liked Songs",
	app.BrowseRecent:    "Recently played",
	app.BrowseQueue:     "Up next",
	app.BrowsePlaylists: "Your playlists",
}

func browseCmd(service app.PlayerService, title string, request app.BrowseRequest) tea.Cmd {
	return func() tea.Msg {
		page, err := service.Browse(context.Background(), request)
		return browseMsg{title: title, request: request, page: page, err: err}
	}
}

func (m *model) browseLibrary(kind app.BrowseKind) tea.Cmd {
	m.setLastAction("Loading "+libraryTitles[kind]+"...", false)
	return browseCmd(m.service, libraryTitles[kind], app.BrowseRequest{Kind: kind})
}

// openSelection lists what is inside the selected playlist, album, or artist.
func (m *model) openSelection() tea.Cmd {
	item, ok := m.list.SelectedItem().(resultItem)
	if !ok || item.kind == "track" {
		return nil
	}
	m.setLastAction("Opening "+item.title+"...", false)
	return browseCmd(m.service, item.title, app.BrowseRequest{Kind: app.BrowseKind(item.kind), URI: item.uri})
}

func (m *model) queueSelection() tea.Cmd {
	item, ok := m.list.SelectedItem().(resultItem)
	if !ok {
		return nil
	}
	service := m.service
	return func() tea.Msg {
		if item.kind != "track" {
			return actionMsg{err: fmt.Errorf("only tracks can be added to the queue; press o to open this %s", item.kind)}
		}
		return actionMsg{text: "Added to queue: " + item.title, err: service.AddToQueue(context.Background(), item.uri)}
	}
}

func (m *model) applyBrowse(msg browseMsg) tea.Cmd {
	loadingMore := msg.request.Offset > 0
	current := m.listMode == listModeBrowse && m.browse.request.Kind == msg.request.Kind && m.browse.request.URI == msg.request.URI
	if loadingMore && (!current || msg.request.Offset != m.browse.nextOffset) {
		return nil // the user has moved on, or this page was already added
	}
	if msg.err != nil {
		m.browse.loading = false
		m.setLastAction(msg.err.Error(), true)
		m.showBannerForError(msg.err)
		return nil
	}

	items := itemsFromSearchItems(msg.page.Items)
	if loadingMore {
		items = append(append([]list.Item(nil), m.list.Items()...), items...)
	} else {
		m.pushViewState()
		m.listMode = listModeBrowse
		m.query = ""
		m.browse = browseState{title: msg.title, request: msg.request}
	}
	m.browse.nextOffset = msg.page.NextOffset
	m.browse.loading = false
	m.list.SetItems(items)
	m.resultCount = len(items)
	if !loadingMore {
		m.list.Select(0)
		m.setLastAction("", false)
		m.clearBanner()
	}
	return m.loadMore() // unavailable items can leave a page nearly empty
}

func (m *model) loadMore() tea.Cmd {
	if m.listMode != listModeBrowse || m.browse.loading || m.browse.nextOffset == 0 {
		return nil
	}
	if m.list.Index() < len(m.list.Items())-loadMoreThreshold {
		return nil
	}
	m.browse.loading = true
	request := m.browse.request
	request.Offset = m.browse.nextOffset
	return browseCmd(m.service, m.browse.title, request)
}

// playSelected plays the selected item. Inside a listing, playback continues with the
// tracks that follow it.
func (m *model) playSelected(item resultItem) tea.Cmd {
	m.setLastAction(fmt.Sprintf("Playing %s: %s", item.kind, item.title), false)
	if m.listMode != listModeBrowse || item.kind != "track" {
		return playItemCmd(m.service, item)
	}

	request := app.PlayRequest{}
	switch m.browse.request.Kind {
	case app.BrowsePlaylist, app.BrowseAlbum:
		request.ContextURI = m.browse.request.URI
		request.TrackURI = item.uri
	default:
		for _, entry := range m.list.Items()[m.list.Index():] {
			if track, ok := entry.(resultItem); ok && len(request.TrackURIs) < maxPlayTracks {
				request.TrackURIs = append(request.TrackURIs, track.uri)
			}
		}
	}
	return playRequestCmd(m.service, item, request)
}

func playItemCmd(service app.PlayerService, item resultItem) tea.Cmd {
	if item.kind == "track" {
		return playRequestCmd(service, item, app.PlayRequest{TrackURIs: []string{item.uri}})
	}
	return playRequestCmd(service, item, app.PlayRequest{ContextURI: item.uri})
}

func playRequestCmd(service app.PlayerService, item resultItem, request app.PlayRequest) tea.Cmd {
	return func() tea.Msg {
		return actionMsg{text: fmt.Sprintf("Playing %s: %s", item.kind, item.title), err: service.Play(context.Background(), request)}
	}
}
