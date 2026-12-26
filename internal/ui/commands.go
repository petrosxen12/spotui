package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/petrosxen12/spotui/internal/app"
	"github.com/sahilm/fuzzy"
)

type slashCommand struct {
	name        string
	usage       string
	description string
}

var slashCommands = []slashCommand{
	{name: "/details", usage: "/details", description: "show details for the current track"},
	{name: "/like", usage: "/like", description: "toggle Liked Songs for the current track"},
	{name: "/help", usage: "/help", description: "show command help"},
	{name: "/local", usage: "/local start", description: "start the lightweight local player"},
	{name: "/local", usage: "/local stop", description: "stop the lightweight local player"},
	{name: "/local", usage: "/local use", description: "start and select the local player"},
	{name: "/local", usage: "/local status", description: "show local-player status"},
	{name: "/local", usage: "/local reset", description: "kill the current local player and clear runtime metadata"},
	{name: "/next", usage: "/next", description: "skip to the next item"},
	{name: "/prev", usage: "/prev", description: "go back to the previous item"},
	{name: "/pause", usage: "/pause", description: "pause playback"},
	{name: "/resume", usage: "/resume", description: "resume playback"},
	{name: "/volume", usage: "/volume <0-100|+n|-n>", description: "set or change the volume"},
	{name: "/seek", usage: "/seek <m:ss|+s|-s>", description: "jump within the current track"},
	{name: "/shuffle", usage: "/shuffle", description: "toggle shuffle"},
	{name: "/repeat", usage: "/repeat <off|context|track>", description: "set repeat, or cycle it with no argument"},
	{name: "/devices", usage: "/devices", description: "show available devices in the list"},
	{name: "/device", usage: "/device <name>", description: "move playback to a device by name"},
	{name: "/play", usage: "/play <query|index>", description: "play from the last search results"},
	{name: "/quit", usage: "/quit", description: "quit the TUI"},
}

func parseSlashInput(raw string) (command string, arg string, hasSpace bool) {
	trimmed := strings.TrimPrefix(raw, "/")
	if idx := strings.Index(trimmed, " "); idx >= 0 {
		return trimmed[:idx], strings.TrimLeft(trimmed[idx+1:], " "), true
	}
	return trimmed, "", false
}

func (m model) hasExactCommand(raw string) bool {
	command, _, _ := parseSlashInput(raw)
	for _, candidate := range slashCommands {
		if strings.TrimPrefix(candidate.name, "/") == command {
			return true
		}
	}
	return false
}

func (m *model) runSlashCommand(raw string) tea.Cmd {
	command, arg, hasSpace := parseSlashInput(raw)
	if !hasSpace && !m.hasExactCommand(raw) && len(m.suggestions) > 0 {
		m.acceptSuggestion()
		return nil
	}

	switch command {
	case "details":
		return fetchTrackDetailsCmd(m.service)
	case "like":
		return toggleLikeCmd(m.service)
	case "help":
		return showHelpCmd
	case "local":
		action := strings.TrimSpace(arg)
		switch action {
		case "start":
			return startLocalPlayerCmd(m.service)
		case "stop":
			return stopLocalPlayerCmd(m.service)
		case "use":
			return useLocalPlayerCmd(m.service)
		case "status":
			return localPlayerStatusActionCmd(m.service)
		case "reset":
			return resetLocalPlayerCmd(m.service)
		default:
			return func() tea.Msg { return actionMsg{text: "Usage: /local <start|stop|use|status|reset>", err: nil} }
		}
	case "next":
		return m.next()
	case "prev":
		return m.previous()
	case "pause":
		return m.setPlaying(false)
	case "resume":
		return m.setPlaying(true)
	case "volume":
		percent, err := parseVolume(strings.TrimSpace(arg), m.playback.Volume)
		if err != nil {
			return func() tea.Msg { return actionMsg{err: err} }
		}
		return m.setVolume(percent)
	case "seek":
		position, err := parseSeek(strings.TrimSpace(arg), m.currentProgress())
		if err != nil {
			return func() tea.Msg { return actionMsg{err: err} }
		}
		return m.seekTo(position)
	case "shuffle":
		return m.setShuffle(!m.playback.Shuffle)
	case "repeat":
		mode := m.playback.Repeat.Next()
		if value := strings.TrimSpace(arg); value != "" {
			parsed, err := app.ParseRepeatMode(value)
			if err != nil {
				return func() tea.Msg { return actionMsg{err: err} }
			}
			mode = parsed
		}
		return m.setRepeat(mode)
	case "devices":
		return fetchDevicesCmd(m.service, true)
	case "device":
		needle := strings.TrimSpace(arg)
		if needle == "" {
			return func() tea.Msg { return actionMsg{text: "Usage: /device <name>", err: nil} }
		}
		return selectDeviceByNameCmd(m.service, needle)
	case "play":
		ref := strings.TrimSpace(arg)
		if ref == "" {
			return func() tea.Msg { return actionMsg{text: "Usage: /play <query|index>", err: nil} }
		}
		return m.playFromLastResultsCmd(ref)
	case "quit":
		return tea.Quit
	default:
		return func() tea.Msg { return actionMsg{text: fmt.Sprintf("Unknown command /%s", command), err: nil} }
	}
}

func (m model) playFromLastResultsCmd(ref string) tea.Cmd {
	return func() tea.Msg {
		item, err := m.resolvePlayable(ref)
		if err != nil {
			return actionMsg{text: err.Error(), err: err}
		}
		switch item.kind {
		case "track":
			return actionMsg{text: "Playing track: " + item.title, err: m.service.PlayTrack(context.Background(), item.uri)}
		case "playlist":
			return actionMsg{text: "Playing playlist: " + item.title, err: m.service.PlayPlaylist(context.Background(), item.uri)}
		default:
			err := fmt.Errorf("unsupported item type %q", item.kind)
			return actionMsg{text: err.Error(), err: err}
		}
	}
}

func (m model) resolvePlayable(ref string) (resultItem, error) {
	playables := m.lastPlayableItems()
	if len(playables) == 0 {
		return resultItem{}, fmt.Errorf("no search results available; run a search first")
	}
	if idx, err := strconv.Atoi(ref); err == nil {
		if idx <= 0 || idx > len(playables) {
			return resultItem{}, fmt.Errorf("play index %d is out of range", idx)
		}
		return playables[idx-1], nil
	}

	ref = strings.TrimSpace(ref)
	lowerRef := strings.ToLower(ref)
	exact := make([]resultItem, 0, 1)
	substrings := make([]resultItem, 0)
	for _, item := range playables {
		lowerTitle := strings.ToLower(item.title)
		switch {
		case lowerTitle == lowerRef:
			exact = append(exact, item)
		case strings.Contains(lowerTitle, lowerRef):
			substrings = append(substrings, item)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return resultItem{}, fmt.Errorf("multiple search results matched %q; use /play <index>", ref)
	case len(substrings) == 1:
		return substrings[0], nil
	case len(substrings) > 1:
		return resultItem{}, fmt.Errorf("multiple search results matched %q; use /play <index>", ref)
	}

	targets := make([]string, 0, len(playables))
	for _, item := range playables {
		targets = append(targets, item.title)
	}
	matches := fuzzy.Find(ref, targets)
	if len(matches) == 0 {
		return resultItem{}, fmt.Errorf("no search result matched %q", ref)
	}
	if len(matches) > 1 && matches[0].Score == matches[1].Score {
		return resultItem{}, fmt.Errorf("multiple search results matched %q; use /play <index>", ref)
	}
	return playables[matches[0].Index], nil
}

func (m model) lastPlayableItems() []resultItem {
	items := itemsFromResults(m.lastResults)
	playables := make([]resultItem, 0, len(items))
	for _, item := range items {
		if playable, ok := item.(resultItem); ok {
			playables = append(playables, playable)
		}
	}
	return playables
}

func checkConnectionCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		user, err := service.CurrentUser(context.Background())
		return connectionMsg{user: user, err: err}
	}
}

func searchCmd(service app.PlayerService, query string) tea.Cmd {
	return func() tea.Msg {
		results, err := service.Search(context.Background(), query)
		return searchMsg{query: query, results: results, err: err}
	}
}

func fetchDevicesCmd(service app.PlayerService, pushHistory bool) tea.Cmd {
	return func() tea.Msg {
		devices, err := service.ListDevices(context.Background())
		return devicesMsg{devices: devices, err: err, pushHistory: pushHistory}
	}
}

func refreshDeviceCacheCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		devices, err := service.ListDevices(context.Background())
		return deviceCacheMsg{devices: devices, err: err}
	}
}

func selectDeviceByNameCmd(service app.PlayerService, name string) tea.Cmd {
	return func() tea.Msg {
		device, err := service.SetDeviceByName(context.Background(), name)
		return deviceSelectedMsg{device: device, err: err}
	}
}

func selectDeviceByIDCmd(service app.PlayerService, id string, name string) tea.Cmd {
	return func() tea.Msg {
		err := service.SetDeviceByID(context.Background(), id)
		return deviceSelectedMsg{device: app.Device{ID: id, Name: name}, err: err}
	}
}

func fetchPlaybackCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		state, err := service.GetPlaybackState(context.Background())
		return playbackMsg{state: state, err: err}
	}
}

func fetchSettledPlaybackCmd(service app.PlayerService) tea.Cmd {
	return tea.Tick(controlSettleDelay, func(time.Time) tea.Msg { return fetchPlaybackCmd(service)() })
}

func fetchTrackDetailsCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		details, err := service.GetCurrentTrackDetails(context.Background())
		return trackDetailsMsg{details: details, err: err}
	}
}

func toggleLikeCmd(service app.PlayerService) tea.Cmd {
	return func() tea.Msg {
		liked, err := service.ToggleLike(context.Background())
		if err != nil {
			return actionMsg{err: err}
		}
		if liked {
			return actionMsg{text: "Added to Liked Songs"}
		}
		return actionMsg{text: "Removed from Liked Songs"}
	}
}

func pollPlaybackCmd(interval time.Duration, generation int) tea.Cmd {
	return tea.Tick(interval, func(tickedAt time.Time) tea.Msg {
		return pollTickMsg{at: tickedAt.Round(0), generation: generation}
	})
}

func pollLocalPlayerCmd(interval time.Duration, generation int) tea.Cmd {
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return localPlayerPollTickMsg{generation: generation}
	})
}

func bootAnimationCmd() tea.Cmd {
	return tea.Tick(180*time.Millisecond, func(time.Time) tea.Msg {
		return bootAnimationMsg{}
	})
}

func playSelectionCmd(service app.PlayerService, item resultItem) tea.Cmd {
	return func() tea.Msg {
		var err error
		switch item.kind {
		case "track":
			err = service.PlayTrack(context.Background(), item.uri)
		case "playlist":
			err = service.PlayPlaylist(context.Background(), item.uri)
		default:
			err = fmt.Errorf("unsupported selection type %q", item.kind)
		}
		return actionMsg{text: fmt.Sprintf("Playing %s: %s", item.kind, item.title), err: err}
	}
}
