package spotify

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/petrosxen12/spotui/internal/spoterr"
)

func TestSearchStripsTerminalEscapes(t *testing.T) {
	client := newSavedTrackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tracks":{"items":[null]},"playlists":{"items":[null,
			{"id":"p","uri":"spotify:playlist:p","name":"Mix\u001b]0;pwned\u0007","owner":{"display_name":"Eve\u001b[2J"}}]}}`)
	})

	results, err := client.Search(context.Background(), "mix")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if got := results.Playlists[1]; got.Name != "Mix]0;pwned" || got.Owner.DisplayName != "Eve[2J" {
		t.Fatalf("playlist = %+v, want escape characters removed", got)
	}
}

func TestPlaylistTracksReadsItemsAndNextPage(t *testing.T) {
	client := newSavedTrackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/playlists/p1/items" || r.URL.Query().Get("offset") != "100" {
			t.Errorf("request = %s", r.URL)
		}
		_, _ = io.WriteString(w, `{"next":"more","items":[{"item":{"name":"New","uri":"spotify:track:1"}},{"track":{"name":"Old","uri":"spotify:track:2"}},{"item":null}]}`)
	})
	page, err := client.PlaylistTracks(context.Background(), "p1", 100)
	if err != nil {
		t.Fatal(err)
	}
	if page.NextOffset != 200 || page.Items[0].Name != "New" || page.Items[1].Name != "Old" {
		t.Fatalf("page = %+v", page)
	}
}

func TestNotFoundOnlyMeansNoDeviceForPlayerRequests(t *testing.T) {
	for path, want := range map[string]spoterr.Kind{"/me/player/pause": spoterr.KindNoActiveDevice, "/playlists/x/items": spoterr.KindNotFound} {
		if got := spoterr.KindOf(classifyError(path, http.StatusNotFound, nil, nil)); got != want {
			t.Errorf("%s: kind = %q, want %q", path, got, want)
		}
	}
}
