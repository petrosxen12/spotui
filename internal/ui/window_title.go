package ui

import (
	"strings"

	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/safetext"
)

func playbackWindowTitle(state app.PlaybackState) string {
	// Metadata must not introduce terminal control sequences into the title.
	clean := func(value string) string {
		return strings.TrimSpace(safetext.Clean(value))
	}
	title := clean(state.ItemName)
	if title == "" {
		return "spotui"
	}
	if artist := clean(state.ArtistName); artist != "" {
		title += " — " + artist
	}
	return title + " | spotui"
}
