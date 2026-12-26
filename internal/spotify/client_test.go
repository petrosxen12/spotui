package spotify

import (
	"context"
	"io"
	"net/http"
	"testing"
)

func TestSearchStripsTerminalEscapesAndSkipsUnavailableItems(t *testing.T) {
	client := newSavedTrackTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"tracks":{"items":[null]},"playlists":{"items":[null,
			{"id":"p","uri":"spotify:playlist:p","name":"Mix\u001b]0;pwned\u0007","owner":{"display_name":"Eve\u001b[2J"}}]}}`)
	})

	results, err := client.Search(context.Background(), "mix")
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results.Tracks) != 0 || len(results.Playlists) != 1 {
		t.Fatalf("results = %+v, want only the available playlist", results)
	}
	if got := results.Playlists[0]; got.Name != "Mix]0;pwned" || got.Subtitle != "Eve[2J" {
		t.Fatalf("playlist = %+v, want escape characters removed", got)
	}
}
