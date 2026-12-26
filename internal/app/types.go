package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type User struct {
	ID          string
	DisplayName string
}

type SearchItem struct {
	ID       string
	Name     string
	URI      string
	Subtitle string
	Kind     string
}

type Results struct {
	Tracks    []SearchItem
	Albums    []SearchItem
	Artists   []SearchItem
	Playlists []SearchItem
}

// BrowseKind names a listing that can be opened.
type BrowseKind string

const (
	BrowseLiked     BrowseKind = "liked"
	BrowseRecent    BrowseKind = "recent"
	BrowseQueue     BrowseKind = "queue"
	BrowsePlaylists BrowseKind = "playlists"
	BrowsePlaylist  BrowseKind = "playlist"
	BrowseAlbum     BrowseKind = "album"
	BrowseArtist    BrowseKind = "artist"
)

// BrowseRequest identifies a page of a listing. URI is set for playlists, albums, and artists.
type BrowseRequest struct {
	Kind   BrowseKind
	URI    string
	Offset int
}

// BrowsePage holds one page of items. NextOffset is 0 on the last page.
type BrowsePage struct {
	Items      []SearchItem
	NextOffset int
}

// PlayRequest starts a context (album, artist, or playlist), optionally at TrackURI, or a
// plain list of tracks when ContextURI is empty.
type PlayRequest struct {
	ContextURI string
	TrackURI   string
	TrackURIs  []string
}

type Device struct {
	ID       string
	Name     string
	Type     string
	IsActive bool
}

type LocalPlayerBinary struct {
	Available bool
}

type LocalPlayerProcess struct {
	State string
}

type LocalPlayerMessage struct {
	Text string
}

type LocalPlayerDevice struct {
	ID   string
	Name string
}

type LocalPlayerStatus struct {
	// Unsupported is set on platforms where spotui cannot manage a local player.
	Unsupported    bool
	Enabled        bool
	Binary         LocalPlayerBinary
	Process        LocalPlayerProcess
	Device         LocalPlayerDevice
	Message        LocalPlayerMessage
	ConfiguredName string
	LogPath        string
}

type PlaybackState struct {
	Device           Device
	IsPlaying        bool
	Progress         time.Duration
	Duration         time.Duration
	ItemName         string
	ArtistName       string
	AlbumArtURL      string
	ItemURI          string
	ContextURI       string
	CurrentlyPlaying string
	NextItemName     string
	NextArtistName   string
	Volume           int
	HasVolume        bool
	Shuffle          bool
	Repeat           RepeatMode
}

type RepeatMode string

const (
	RepeatOff     RepeatMode = "off"
	RepeatContext RepeatMode = "context"
	RepeatTrack   RepeatMode = "track"
)

// Next returns the mode a repeat button would switch to.
func (r RepeatMode) Next() RepeatMode {
	switch r {
	case RepeatContext:
		return RepeatTrack
	case RepeatTrack:
		return RepeatOff
	default:
		return RepeatContext
	}
}

func ParseRepeatMode(value string) (RepeatMode, error) {
	switch mode := RepeatMode(value); mode {
	case RepeatOff, RepeatContext, RepeatTrack:
		return mode, nil
	default:
		return "", fmt.Errorf("repeat must be off, context, or track")
	}
}

type TrackDetails struct {
	Title                  string
	Artists                string
	Album                  string
	DeviceName             string
	TrackURI               string
	ContextURI             string
	IsPlaying              bool
	Progress               time.Duration
	Duration               time.Duration
	Explicit               bool
	Popularity             int
	AudioFeaturesAvailable bool
	AudioFeaturesNote      string
	Danceability           float64
	Energy                 float64
	Valence                float64
	Acousticness           float64
	Instrumentalness       float64
	Liveness               float64
	Speechiness            float64
	Tempo                  float64
	Key                    int
	Mode                   int
	TimeSignature          int
}

// ParsePosition reads a track position written as seconds or m:ss.
func ParsePosition(value string) (time.Duration, error) {
	minutes, seconds, hasMinutes := strings.Cut(value, ":")
	if !hasMinutes {
		minutes, seconds = "0", value
	}
	m, minutesErr := strconv.Atoi(minutes)
	s, secondsErr := strconv.Atoi(seconds)
	if minutesErr != nil || secondsErr != nil || m < 0 || s < 0 || (hasMinutes && s > 59) {
		return 0, fmt.Errorf("position must look like 1:30 or 90")
	}
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second, nil
}
