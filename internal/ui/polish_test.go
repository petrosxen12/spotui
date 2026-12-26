package ui

import (
	"strings"
	"testing"

	"github.com/petrosxen12/spotui/internal/app"
)

func TestCommandSuggestionsFitNarrowTerminal(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.width, m.height = 54, 14
	for _, command := range slashCommands {
		m.suggestions = []suggestion{{value: command.usage, description: command.description}}
		m.suggestionsOpen = true
		if view := m.suggestionsView(m.layoutMetrics()); strings.Contains(view, "…") {
			t.Errorf("suggestion is cut off: %q", view)
		}
	}
}

func TestContextRailCountsResultsWithoutHeadings(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.width, m.height = 144, 34
	m.list.SetItems(itemsFromResults(app.Results{
		Tracks:    []app.SearchItem{{Name: "One", URI: "1"}, {Name: "Two", URI: "2"}},
		Playlists: []app.SearchItem{{Name: "Mix", URI: "3"}},
	}))
	m.resultCount = 3
	m.list.Select(4) // the playlist, below two headings
	if rail := m.contextRailView(m.layoutMetrics()); !strings.Contains(rail, "3 of 3") || !strings.Contains(rail, "0 left") {
		t.Fatalf("rail position is wrong:\n%s", rail)
	}
}

func TestContextRailShowsMoreItemsToLoad(t *testing.T) {
	m := browseModel(&browseService{}, app.BrowseLiked)
	if rail := m.contextRailView(m.layoutMetrics()); !strings.Contains(rail, "1 of 20+") {
		t.Fatalf("rail hides that more items will load:\n%s", rail)
	}
}

func TestMissingPlayerIsExplainedOnce(t *testing.T) {
	m := newModel(stubPlayerService{})
	m.width, m.height = 100, 30
	m.resize()
	m.localPlayer = localPlayerStatus{supported: true, message: "spotifyd binary not found"}
	if got := strings.Count(m.View(), "spotifyd binary not found"); got != 1 {
		t.Fatalf("explanation shown %d times, want 1", got)
	}
}

func TestSVGSpansKeepColorAndWeight(t *testing.T) {
	got := svgSpans("a<\x1b[1;38;2;29;185;84mb\x1b[0m c")
	want := `<tspan>a&lt;</tspan><tspan font-weight="bold" fill="rgb(29,185,84)">b</tspan><tspan> c</tspan>`
	if got != want {
		t.Fatalf("svgSpans() = %s, want %s", got, want)
	}
}
