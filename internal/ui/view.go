package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	spotifyGreen = lipgloss.Color("#1DB954")

	pageStyle = lipgloss.NewStyle().
			Padding(0, 1)

	playbarStyle = lipgloss.NewStyle().
			MarginBottom(1)

	panelStyle = lipgloss.NewStyle().
			Padding(0, 0)

	panelFocusedStyle = panelStyle.Copy().
				Bold(true)

	commandBarStyle = lipgloss.NewStyle()

	eyebrowStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#66706B", Dark: "#8A948F"}).
			Bold(true)

	statusRowStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#7A837F", Dark: "#8E9793"})

	kickerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6E7772", Dark: "#737C78"})

	titleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#111513", Dark: "#F3F6F4"}).
			Bold(true)

	nowPlayingHeroStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#111513", Dark: "#F6F8F7"}).
				Bold(true)

	nowPlayingMutedStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#7A837F", Dark: "#8E9793"})

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#505854", Dark: "#C7CECA"})

	metaPillStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#7A847F", Dark: "#8B938F"}).
			Bold(true)

	infoStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#59615D", Dark: "#BAC1BD"})

	successStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#355B45", Dark: "#8FD0A7"})

	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#8A3B2E", Dark: "#FF8A7A"})

	bannerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.AdaptiveColor{Light: "#C24934", Dark: "#FF9A87"})

	commandHintStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#707874", Dark: "#838A87"})

	inputShellStyle = lipgloss.NewStyle().
			Padding(0, 0)

	suggestionSelectedStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#111513", Dark: "#F3F6F4"}).
				Bold(true)

	selectedRowStyle = lipgloss.NewStyle().
				Padding(0, 0)

	selectedTitleStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#111513", Dark: "#F4F7F5"}).
				Bold(true)

	selectedDescStyle = lipgloss.NewStyle().
				Foreground(lipgloss.AdaptiveColor{Light: "#59615D", Dark: "#C7CECA"})

	rowTitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#18201D", Dark: "#E7ECE9"})

	rowDescStyle = lipgloss.NewStyle().
			Foreground(lipgloss.AdaptiveColor{Light: "#6A726E", Dark: "#7F8884"})

	contextRailStyle = lipgloss.NewStyle().
				BorderLeft(true).
				BorderStyle(lipgloss.NormalBorder()).
		// Muted further than the results panel's own borders — QA review flagged
		// the rail's vertical rule as visually competing with the results column,
		// which should read as the primary element. Kept close in tone to the page
		// background rather than the border's original mid-gray, so it recedes.
		BorderForeground(lipgloss.AdaptiveColor{Light: "#909691", Dark: "#454B47"}).
		PaddingLeft(2)
)

func (m model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "Loading spotui..."
	}

	layout := m.layoutMetrics()
	m.resizeWithLayout(layout)

	page := pageStyle.Copy().Padding(layout.pagePaddingY, layout.pagePaddingX)
	playbar := m.playbarContainerStyle(layout).Width(layout.bodyWidth).Render(m.playbarView(layout))

	commandBar := m.commandBarContainerStyle().Width(layout.bodyWidth).Render(m.commandBarView(layout))

	mainContent := m.resultsPanel(layout.mainWidth, layout)
	if layout.railEnabled {
		rail := contextRailStyle.Width(layout.railWidth).MaxHeight(lipgloss.Height(mainContent)).Render(m.contextRailView(layout))
		mainContent = lipgloss.JoinHorizontal(
			lipgloss.Top,
			mainContent,
			"    ",
			rail,
		)
	}

	mainSections := []string{
		playbar,
		commandBar,
		mainContent,
	}
	if layout.footerVisible {
		mainSections = append(mainSections, m.footerPanel(layout.mainWidth, layout))
	}
	// Terminals scroll when given too many lines, which hides the top of the interface.
	return page.Width(m.width).MaxHeight(m.height).Render(strings.Join(mainSections, "\n"))
}

func (m model) playbarContainerStyle(layout layoutMetrics) lipgloss.Style {
	if layout.heightCompact {
		return playbarStyle.Copy().MarginBottom(0)
	}
	return playbarStyle
}

func (m model) commandBarContainerStyle() lipgloss.Style {
	style := commandBarStyle
	return style
}

func (m model) playbarView(layout layoutMetrics) string {
	status := "Idle"
	if m.playback.Device.ID != "" && !m.playback.IsPlaying {
		status = "Paused"
	}
	if m.playback.IsPlaying {
		status = "Playing"
	}

	title := "Nothing playing"
	if m.playback.ItemName != "" {
		title = m.playback.ItemName
	}

	artist := ""
	if m.playback.ArtistName != "" {
		artist = m.playback.ArtistName
	}

	device := ""
	if m.playback.Device.Name != "" {
		device = m.playback.Device.Name
	}

	progress := m.progressBar(layout.playbarProgressLen)
	timing := formatDuration(m.currentProgress()) + " / " + formatDuration(m.playback.Duration)
	progressGroup := m.playbarProgressView(layout, progress, timing)
	statusRow := m.playbarStatusRow(layout.bodyWidth, strings.ToLower(status), device)
	if layout.playbarMinimal {
		primary := m.playbarPrimaryLine(layout.bodyWidth, title)
		return strings.Join([]string{
			statusRow,
			primary,
			progressGroup,
		}, "\n")
	}
	if layout.playbarCompact {
		if layout.bodyWidth < 36 {
			return strings.Join([]string{
				statusRow,
				m.playbarPrimaryLine(layout.bodyWidth, title),
				progressGroup,
			}, "\n")
		}
		secondaryParts := make([]string, 0, 2)
		if artist != "" {
			secondaryParts = append(secondaryParts, artist)
		}
		if m.playback.IsPlaying && m.playback.NextItemName != "" && layout.bodyWidth >= 64 {
			secondaryParts = append(secondaryParts, "next "+m.playback.NextItemName)
		}
		lines := []string{
			statusRow,
			m.playbarPrimaryLine(layout.bodyWidth, title),
			progressGroup,
		}
		if len(secondaryParts) > 0 {
			lines = append(lines[0:2], append([]string{subtitleStyle.Render(joinAndTruncate(layout.bodyWidth, "  ·  ", secondaryParts...))}, lines[2:]...)...)
		}
		return strings.Join(lines, "\n")
	}

	titleWidth := maxInt(1, layout.bodyWidth-lipgloss.Width(progressGroup)-2)
	titleText := m.nowPlayingTitleStyle().Render(truncateText(title, titleWidth))
	if titleWidth >= 18 {
		titleLine := lipgloss.JoinHorizontal(
			lipgloss.Left,
			titleText,
			strings.Repeat(" ", maxInt(2, layout.bodyWidth-lipgloss.Width(titleText)-lipgloss.Width(progressGroup))),
			progressGroup,
		)
		metaParts := make([]string, 0, 2)
		if artist != "" {
			metaParts = append(metaParts, artist)
		}
		if m.playback.IsPlaying && m.playback.NextItemName != "" && layout.bodyWidth >= 84 {
			metaParts = append(metaParts, "next "+m.playback.NextItemName)
		}
		lines := []string{
			statusRow,
			titleLine,
		}
		if len(metaParts) > 0 {
			lines = append(lines, subtitleStyle.Render(joinAndTruncate(layout.bodyWidth, "  ·  ", metaParts...)))
		}
		return strings.Join(lines, "\n")
	}

	lines := []string{
		statusRow,
		m.playbarPrimaryLine(layout.bodyWidth, title),
		progressGroup,
	}
	if artist != "" {
		lines = append(lines[0:2], append([]string{subtitleStyle.Render(truncateText(artist, layout.bodyWidth))}, lines[2:]...)...)
	}
	return strings.Join(lines, "\n")
}

func (m model) playbarStatusRow(width int, status string, device string) string {
	parts := []string{m.playingStatusStyle().Render("● " + status)}
	if connection := m.connectionBadge(width); connection != "" {
		parts = append(parts, connection)
	}
	if width >= 64 {
		parts = append(parts, m.playbackModes()...)
	}
	return statusRowStyle.Render(joinAndTruncate(width, "  ·  ", parts...))
}

func (m model) playbarPrimaryLine(width int, title string) string {
	return nowPlayingHeroStyle.Copy().Width(width).Render(truncateText(title, width))
}

func (m model) playbarProgressView(layout layoutMetrics, progress string, timing string) string {
	if layout.bodyWidth <= 0 {
		return ""
	}
	timingText := truncateText(timing, layout.bodyWidth)
	if layout.bodyWidth < 20 || progress == "" {
		return infoStyle.Render(timingText)
	}

	barWidth := layout.bodyWidth - lipgloss.Width(timingText) - 2
	if barWidth < 4 {
		return infoStyle.Render(timingText)
	}
	barWidth = minInt(barWidth, layout.playbarProgressLen)

	return lipgloss.JoinHorizontal(
		lipgloss.Left,
		kickerStyle.Render(m.progressBar(barWidth)),
		"  ",
		infoStyle.Render(timingText),
	)
}

func (m model) resultsPanel(width int, layout layoutMetrics) string {
	style := panelStyle
	if !m.inputFocused {
		style = panelFocusedStyle
	}

	header := "Results"
	switch m.listMode {
	case listModeDevices:
		header = "Devices"
	case listModeHelp:
		header = "Help"
	case listModeBrowse:
		header = m.browse.title
	case listModeSearch:
		if m.query != "" {
			header = fmt.Sprintf("Results for %q", m.query)
		} else if m.resultCount == 0 && !m.bootAnimationDone {
			header = m.bootLoadingText()
		} else if m.resultCount == 0 && m.bootAnimationDone {
			header = ""
		}
	}

	countLabel := ""
	switch m.listMode {
	case listModeDevices:
		countLabel = countOf(m.resultCount, "device")
	case listModeHelp:
		countLabel = fmt.Sprintf("%d shortcuts and commands", m.resultCount)
	case listModeBrowse:
		countLabel = countOf(m.resultCount, "item")
		if m.browse.nextOffset > 0 {
			countLabel = fmt.Sprintf("%d+ items", m.resultCount)
		}
	case listModeSearch:
		if m.resultCount > 0 {
			countLabel = countOf(m.resultCount, "item")
		} else if m.query != "" {
			countLabel = "No results yet"
		}
	}
	body := m.list.View()
	if m.resultCount == 0 {
		switch m.listMode {
		case listModeDevices:
			body = subtitleStyle.Render("Run /devices to refresh the available playback devices.")
		case listModeHelp:
			body = subtitleStyle.Render("Type /help to load the command list.")
		case listModeBrowse:
			body = subtitleStyle.Render("Nothing here yet.")
		default:
			body = m.emptyResultsView(width)
		}
	}

	header = truncateText(header, width)
	countLabel = truncateText(countLabel, width)

	lines := make([]string, 0, 4)
	if header != "" {
		lines = append(lines, eyebrowStyle.Render(header))
	}
	progressText := strings.TrimSpace(m.listProgressText())
	metaParts := make([]string, 0, 3)
	if countLabel != "" {
		metaParts = append(metaParts, countLabel)
	}
	if progressText != "" {
		metaParts = append(metaParts, progressText)
	}
	if len(metaParts) > 0 {
		lines = append(lines, kickerStyle.Render(joinAndTruncate(width, "  ·  ", metaParts...)))
	}
	if body == "" {
		return style.Width(width).Render(strings.Join(lines, "\n"))
	}
	if layout.heightMode == heightModeMinimal {
		lines = append(lines, body)
	} else {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, body)
	}
	return style.Width(width).Render(strings.Join(lines, "\n"))
}

func (m model) footerPanel(width int, layout layoutMetrics) string {
	if !layout.footerVisible {
		return ""
	}

	currentAction := m.currentLastAction()
	banner := m.currentBanner()
	statusTone := infoStyle
	if m.lastActionErr {
		statusTone = errorStyle
	} else if currentAction != "" {
		statusTone = successStyle.Copy().Foreground(lipgloss.Color(m.vividAccentColor()))
	}

	statusParts := make([]string, 0, 1)
	// The empty results panel already explains a missing local player.
	explained := m.listMode == listModeSearch && m.resultCount == 0 && !m.localPlayer.binaryAvailable && m.localPlayer.message != ""
	if line := m.localPlayer.statusLine(); line != "" && m.playback.Device.ID == "" && !explained {
		statusParts = append(statusParts, line)
	}
	lines := make([]string, 0, 3)
	if len(statusParts) > 0 {
		lines = append(lines, commandHintStyle.Render(joinAndTruncate(width, "  ·  ", statusParts...)))
	}
	if banner != "" {
		tone := commandHintStyle
		if m.bannerIsError {
			tone = bannerStyle
		}
		lines = append(lines, tone.Render(truncateText(banner, width)))
	}
	if layout.footerShowStatus && currentAction != "" && currentAction != banner {
		lines = append(lines, statusTone.Render(truncateText(currentAction, width)))
	}
	if layout.footerShowHints && banner == "" {
		hint := "? help  ·  / commands  ·  ↓ results  ·  ctrl+c quit"
		if !m.inputFocused {
			hint = "? help  ·  enter play  ·  o open  ·  a queue  ·  space pause  ·  tab search  ·  q quit"
		}
		lines = append(lines, commandHintStyle.Render(truncateText(hint, width)))
	}
	return lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
}

func (m model) contextRailView(layout layoutMetrics) string {
	lines := []string{eyebrowStyle.Render("Context")}

	switch m.listMode {
	case listModeDevices:
		lines = append(lines, subtitleStyle.Render("Browsing devices"))
	case listModeHelp:
		lines = append(lines, subtitleStyle.Render("Command reference"))
	case listModeBrowse:
		lines = append(lines, subtitleStyle.Render("Browsing"))
		lines = append(lines, titleStyle.Render(truncateText(m.browse.title, layout.railWidth)))
	default:
		if m.query != "" {
			lines = append(lines, subtitleStyle.Render("Search"))
			lines = append(lines, titleStyle.Render(truncateText(m.query, layout.railWidth)))
		} else {
			lines = append(lines, subtitleStyle.Render("Ready for search"))
		}
	}

	// A single blank line between each grouping read as visually dense in QA review — the
	// rail's several short sections felt busy stacked tightly. Two blank lines gives each
	// grouping clearer separation without changing what's shown or its order.
	if selected := m.selectedContextLines(layout.railWidth); len(selected) > 0 {
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("Selection"))
		lines = append(lines, selected...)
	}

	if index, total := m.listPosition(); total > 0 {
		more := ""
		if m.listMode == listModeBrowse && m.browse.nextOffset > 0 {
			more = "+"
		}
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("List"))
		lines = append(lines, infoStyle.Render(fmt.Sprintf("%d of %d%s", index, total, more)))
		lines = append(lines, infoStyle.Render(fmt.Sprintf("%d%s left", total-index, more)))
	}

	if m.playback.Device.Name != "" {
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("Output"))
		lines = append(lines, infoStyle.Render(truncateText(m.playback.Device.Name, layout.railWidth)))
	} else if line := m.localPlayer.statusLine(); line != "" {
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("Local player"))
		lines = append(lines, infoStyle.Render(truncateText(line, layout.railWidth)))
	}

	if m.playback.NextItemName != "" {
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("Next"))
		lines = append(lines, titleStyle.Render(truncateText(m.playback.NextItemName, layout.railWidth)))
		if m.playback.NextArtistName != "" {
			lines = append(lines, infoStyle.Render(truncateText(m.playback.NextArtistName, layout.railWidth)))
		}
	}

	if depth := len(m.viewHistory); depth > 0 {
		lines = append(lines, "", "")
		lines = append(lines, subtitleStyle.Render("Back"))
		lines = append(lines, infoStyle.Render(fmt.Sprintf("esc × %d", depth)))
	}

	return lipgloss.NewStyle().Width(layout.railWidth).Render(strings.Join(lines, "\n"))
}

func (m model) emptyResultsHint() string {
	if m.playback.Device.ID == "" && m.localPlayer.supported && (m.localPlayer.process == "running" || m.localPlayer.process == "starting") {
		if m.localPlayer.device != "" {
			return "Waiting for " + m.localPlayer.device + " to become the active output."
		}
		return "Waiting for the local player to become the active output."
	}
	if m.playback.Device.ID == "" && m.localPlayer.supported && m.localPlayer.binaryAvailable {
		return "Run /local start to use the local player."
	}
	if m.playback.Device.ID == "" && m.localPlayer.supported && !m.localPlayer.binaryAvailable && m.localPlayer.message != "" {
		return "Local player unavailable: " + m.localPlayer.message
	}
	return ""
}

func (m model) emptyResultsView(width int) string {
	secondary := m.emptyResultsHint()
	if secondary == "" {
		return ""
	}
	return subtitleStyle.Render(truncateText(secondary, width))
}

func (m model) connectionBadge(width int) string {
	connected, label := parseConnectionStatus(m.connectionStatus)
	if label == "" {
		return ""
	}
	if connected {
		return successStyle.Copy().
			Foreground(spotifyGreen).
			Render("● " + truncateText(label, maxInt(12, width/5)))
	}
	return errorStyle.Render("● " + truncateText(label, maxInt(12, width/6)))
}

func parseConnectionStatus(raw string) (bool, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false, ""
	}
	const prefix = "Connected as "
	if strings.HasPrefix(raw, prefix) {
		label := strings.TrimPrefix(raw, prefix)
		if idx := strings.Index(label, " ("); idx > 0 {
			label = label[:idx]
		}
		return true, strings.TrimSpace(label)
	}
	return false, "offline"
}

func (m model) bootLoadingText() string {
	frames := []string{"·  ·  ·", "•  ·  ·", "•  •  ·", "•  •  •"}
	return frames[m.bootFrames%len(frames)]
}

func (m model) commandBarView(layout layoutMetrics) string {
	input := m.input
	input.PromptStyle = m.commandPromptStyle()
	input.TextStyle = m.commandTextStyle()
	input.PlaceholderStyle = commandHintStyle
	input.Cursor.Style = m.commandPromptStyle()

	if popup := m.suggestionsView(layout); popup != "" {
		input.Width = maxInt(1, suggestionContentWidth(layout)-lipgloss.Width(input.Prompt)-1)
		return lipgloss.NewStyle().
			Padding(0, 1).
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(m.vividAccentColor())).
			Width(suggestionContentWidth(layout) + 2).
			Render(strings.Join([]string{popup, input.View()}, "\n"))
	}
	return inputShellStyle.Width(layout.bodyWidth).Render(input.View())
}

// suggestionContentWidth is the text width inside the popup's border and padding.
func suggestionContentWidth(layout layoutMetrics) int {
	return maxInt(1, layout.bodyWidth-6)
}

func (m model) commandPromptStyle() lipgloss.Style {
	if m.inputFocused {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(m.vividAccentColor())).Bold(true)
	}
	return commandHintStyle
}

func (m model) commandTextStyle() lipgloss.Style {
	if m.inputFocused {
		return titleStyle
	}
	return subtitleStyle
}

func (m model) suggestionsView(layout layoutMetrics) string {
	if !m.suggestionsOpen || len(m.suggestions) == 0 {
		return ""
	}
	rows := layout.suggestionRows
	if rows <= 0 {
		rows = maxSuggestionRows
	}
	// Scroll the window so the highlighted suggestion is always on screen.
	start := maxInt(0, m.suggestionIndex-rows+1)
	visible := m.suggestions[start:minInt(start+rows, len(m.suggestions))]
	contentWidth := maxInt(1, suggestionContentWidth(layout)-2)
	lines := make([]string, 0, len(visible))
	for i, suggestion := range visible {
		line := suggestion.value
		if suggestion.description != "" {
			line = joinAndTruncate(contentWidth, "  ", suggestion.value, suggestion.description)
		} else {
			line = truncateText(line, contentWidth)
		}
		if start+i == m.suggestionIndex {
			lines = append(lines, suggestionSelectedStyle.Render("› "+line))
		} else {
			lines = append(lines, commandHintStyle.Render("  "+line))
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) selectedContextLines(width int) []string {
	switch item := m.list.SelectedItem().(type) {
	case resultItem:
		lines := []string{titleStyle.Render(truncateText(item.title, width))}
		if item.description != "" {
			lines = append(lines, infoStyle.Render(truncateText(item.description, width)))
		}
		return lines
	case deviceItem:
		lines := []string{titleStyle.Render(truncateText(item.title, width))}
		if item.description != "" {
			lines = append(lines, infoStyle.Render(truncateText(item.description, width)))
		}
		return lines
	case infoItem:
		lines := []string{titleStyle.Render(truncateText(item.title, width))}
		if item.description != "" {
			lines = append(lines, infoStyle.Render(truncateText(item.description, width)))
		}
		return lines
	default:
		return nil
	}
}

func (m model) playingStatusStyle() lipgloss.Style {
	if m.playback.IsPlaying {
		if m.accentColor != "" {
			return metaPillStyle.Copy().Foreground(lipgloss.Color(m.accentColor)).Bold(true)
		}
		return metaPillStyle.Copy().Foreground(spotifyGreen).Bold(true)
	}
	return metaPillStyle
}

func (m model) nowPlayingTitleStyle() lipgloss.Style {
	if m.playback.IsPlaying && m.accentColor != "" {
		return nowPlayingHeroStyle.Copy().Foreground(lipgloss.Color(m.accentColor))
	}
	if !m.playback.IsPlaying {
		return nowPlayingMutedStyle
	}
	return nowPlayingHeroStyle
}

func countOf(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
