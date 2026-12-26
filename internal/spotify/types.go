package spotify

type User struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type Device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	IsActive bool   `json:"is_active"`
	// VolumePercent is null when the device does not report a volume.
	VolumePercent  *int `json:"volume_percent"`
	SupportsVolume bool `json:"supports_volume"`
}

type Artist struct {
	ID   string `json:"id"`
	URI  string `json:"uri"`
	Name string `json:"name"`
}

type Image struct {
	URL string `json:"url"`
}

// SearchResults may contain zero-valued entries: Spotify returns null in place of items it
// cannot serve.
type SearchResults struct {
	Tracks    []Track
	Albums    []Album
	Artists   []Artist
	Playlists []Playlist
}
