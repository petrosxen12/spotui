package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/petrosxen12/spotui/internal/auth"
	"github.com/petrosxen12/spotui/internal/config"
	"github.com/petrosxen12/spotui/internal/spoterr"
	spotifyapi "github.com/petrosxen12/spotui/internal/spotify"
	"github.com/petrosxen12/spotui/internal/spotifyd"
	"github.com/sahilm/fuzzy"
)

// localPlayerDeviceTimeout bounds how long we wait for a freshly started spotifyd to show
// up in Spotify's device list. This is a separate, slower-moving REST endpoint from the
// realtime Spotify Connect protocol spotifyd itself uses to authenticate, and in practice
// needs meaningfully longer than the couple of seconds spotifyd takes to connect.
const localPlayerDeviceTimeout = 30 * time.Second

type PlayerService interface {
	CurrentUser(ctx context.Context) (User, error)
	Search(ctx context.Context, query string) (Results, error)
	PlayTrack(ctx context.Context, ref string) error
	PlayPlaylist(ctx context.Context, ref string) error
	PlayAlbum(ctx context.Context, ref string) error
	Play(ctx context.Context, request PlayRequest) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	SetVolume(ctx context.Context, percent int) error
	Seek(ctx context.Context, position time.Duration) error
	SetShuffle(ctx context.Context, enabled bool) error
	SetRepeat(ctx context.Context, mode RepeatMode) error
	GetPlaybackState(ctx context.Context) (PlaybackState, error)
	GetCurrentTrackDetails(ctx context.Context) (TrackDetails, error)
	ToggleLike(ctx context.Context) (bool, error)
	ListDevices(ctx context.Context) ([]Device, error)
	Browse(ctx context.Context, request BrowseRequest) (BrowsePage, error)
	AddToQueue(ctx context.Context, ref string) error
	SetDeviceByID(ctx context.Context, id string) error
	SetDeviceByName(ctx context.Context, substring string) (Device, error)
	LocalPlayerStatus(ctx context.Context) (LocalPlayerStatus, error)
	StartLocalPlayer(ctx context.Context) error
	StopLocalPlayer(ctx context.Context) error
	UseLocalPlayer(ctx context.Context) error
	ResetLocalPlayer(ctx context.Context) error
}

type localPlayerManager interface {
	Status(ctx context.Context) (spotifyd.Status, error)
	Start(ctx context.Context) (spotifyd.Status, error)
	Stop(ctx context.Context) error
	Reset(ctx context.Context) error
}

type Service struct {
	cfg     *config.Config
	client  *spotifyapi.Client
	manager *auth.Manager
	local   localPlayerManager

	// saveMu serializes config.json read-modify-write cycles; mu guards cfg and the caches.
	saveMu           sync.Mutex
	mu               sync.RWMutex
	lastSearch       Results
	lastSearchLoaded bool
	queueCache       queueCache
	queueRetryAt     time.Time
}

type queueCache struct {
	trackURI       string
	deviceID       string
	nextItemName   string
	nextArtistName string
	valid          bool
}

func NewPlayerService(cfg *config.Config) (*Service, error) {
	if cfg == nil {
		return nil, errors.New("config is required")
	}

	manager, err := auth.NewManager(cfg)
	if err != nil {
		return nil, err
	}

	svc := &Service{
		cfg:     cfg,
		manager: manager,
		client:  spotifyapi.NewClient(cfg, manager),
	}
	local, err := spotifyd.NewManager(cfg.LocalPlayer)
	if err != nil {
		return nil, err
	}
	svc.local = local
	if len(cfg.LastSearch.Tracks) > 0 || len(cfg.LastSearch.Albums) > 0 || len(cfg.LastSearch.Playlists) > 0 {
		svc.lastSearch = resultsFromConfig(cfg.LastSearch)
		svc.lastSearchLoaded = true
	}

	return svc, nil
}

func (s *Service) CurrentUser(ctx context.Context) (User, error) {
	me, err := s.client.Me(ctx)
	if err != nil {
		return User{}, err
	}
	return User{
		ID:          me.ID,
		DisplayName: me.DisplayName,
	}, nil
}

func (s *Service) Search(ctx context.Context, query string) (Results, error) {
	results, err := s.client.Search(ctx, query)
	if err != nil {
		return Results{}, err
	}

	mapped := mapResults(results)

	s.mu.Lock()
	s.lastSearch = mapped
	s.lastSearchLoaded = true
	s.mu.Unlock()

	lastSearch := config.LastSearch{
		Query:      query,
		Tracks:     searchItemsToConfig(mapped.Tracks),
		Albums:     searchItemsToConfig(mapped.Albums),
		Playlists:  searchItemsToConfig(mapped.Playlists),
		SearchedAt: time.Now().UTC(),
	}
	if err := s.updateConfig(func(cfg *config.Config) { cfg.LastSearch = lastSearch }); err != nil {
		return Results{}, err
	}

	return mapped, nil
}

func (s *Service) PlayTrack(ctx context.Context, ref string) error {
	uri, err := s.resolveRef(ref, "track")
	if err != nil {
		return err
	}
	return s.Play(ctx, PlayRequest{TrackURIs: []string{uri}})
}

func (s *Service) PlayPlaylist(ctx context.Context, ref string) error {
	return s.playContextRef(ctx, ref, "playlist")
}

func (s *Service) PlayAlbum(ctx context.Context, ref string) error {
	return s.playContextRef(ctx, ref, "album")
}

func (s *Service) playContextRef(ctx context.Context, ref string, kind string) error {
	uri, err := s.resolveRef(ref, kind)
	if err != nil {
		return err
	}
	return s.Play(ctx, PlayRequest{ContextURI: uri})
}

func (s *Service) Play(ctx context.Context, request PlayRequest) error {
	if request.ContextURI == "" && len(request.TrackURIs) == 0 {
		return errors.New("nothing to play")
	}
	deviceID, err := s.resolvePlaybackDevice(ctx)
	if err != nil {
		return err
	}
	if request.ContextURI != "" {
		err = s.client.PlayContext(ctx, deviceID, request.ContextURI, request.TrackURI)
	} else {
		err = s.playTracks(ctx, deviceID, request.TrackURIs)
	}
	if err != nil {
		return err
	}
	s.invalidateQueueCache()
	return nil
}

// playTracks plays a plain list of tracks. Players built on librespot, including spotifyd
// 0.4.2, reject those (https://github.com/librespot-org/librespot/pull/1870), so when that
// happens the first track is played from within its album instead.
func (s *Service) playTracks(ctx context.Context, deviceID string, uris []string) error {
	err := s.client.PlayTracks(ctx, deviceID, uris)
	id, isTrack := strings.CutPrefix(uris[0], "spotify:track:")
	if spoterr.KindOf(err) != spoterr.KindRestricted || !isTrack {
		return err
	}
	track, lookupErr := s.client.Track(ctx, id)
	if lookupErr != nil || track.Album.URI == "" {
		return err
	}
	return s.client.PlayContext(ctx, deviceID, track.Album.URI, uris[0])
}

func (s *Service) AddToQueue(ctx context.Context, ref string) error {
	uri, err := s.resolveRef(ref, "track")
	if err != nil {
		return err
	}
	return s.control(ctx, func(ctx context.Context, deviceID string) error {
		return s.client.AddToQueue(ctx, deviceID, uri)
	})
}

func (s *Service) Browse(ctx context.Context, request BrowseRequest) (BrowsePage, error) {
	id := request.URI[strings.LastIndex(request.URI, ":")+1:]
	switch request.Kind {
	case BrowseLiked:
		return browsePage(trackItem)(s.client.SavedTracks(ctx, request.Offset))
	case BrowseRecent:
		return browsePage(trackItem)(s.client.RecentTracks(ctx))
	case BrowsePlaylists:
		return browsePage(playlistItem)(s.client.Playlists(ctx, request.Offset))
	case BrowseAlbum:
		return browsePage(trackItem)(s.client.AlbumTracks(ctx, id, request.Offset))
	case BrowseArtist:
		return browsePage(albumItem)(s.client.ArtistAlbums(ctx, id, request.Offset))
	case BrowsePlaylist:
		page, err := browsePage(trackItem)(s.client.PlaylistTracks(ctx, id, request.Offset))
		if kind := spoterr.KindOf(err); kind == spoterr.KindNotFound {
			err = spoterr.New(kind, "Spotify does not let apps list this playlist, but you can still play it")
		}
		return page, err
	case BrowseQueue:
		queue, err := s.client.GetQueue(ctx)
		if err != nil {
			return BrowsePage{}, err
		}
		return BrowsePage{Items: mapItems(queue.Queue, trackItem)}, nil
	default:
		return BrowsePage{}, fmt.Errorf("unknown listing %q", request.Kind)
	}
}

func browsePage[T any](convert func(T) SearchItem) func(spotifyapi.Page[T], error) (BrowsePage, error) {
	return func(page spotifyapi.Page[T], err error) (BrowsePage, error) {
		if err != nil {
			return BrowsePage{}, err
		}
		return BrowsePage{Items: mapItems(page.Items, convert), NextOffset: page.NextOffset}, nil
	}
}

// mapItems converts API items, dropping the empty ones that stand in for unavailable content.
func mapItems[T any](items []T, convert func(T) SearchItem) []SearchItem {
	mapped := make([]SearchItem, 0, len(items))
	for _, item := range items {
		if converted := convert(item); converted.URI != "" {
			mapped = append(mapped, converted)
		}
	}
	return mapped
}

func trackItem(track spotifyapi.Track) SearchItem {
	return SearchItem{ID: track.ID, Name: track.Name, URI: track.URI, Subtitle: strings.Join(artistNames(track.Artists), ", "), Kind: "track"}
}

func albumItem(album spotifyapi.Album) SearchItem {
	subtitle := strings.Join(artistNames(album.Artists), ", ")
	if year, _, _ := strings.Cut(album.ReleaseDate, "-"); year != "" {
		subtitle += " · " + year
	}
	return SearchItem{ID: album.ID, Name: album.Name, URI: album.URI, Subtitle: subtitle, Kind: "album"}
}

func artistItem(artist spotifyapi.Artist) SearchItem {
	return SearchItem{ID: artist.ID, Name: artist.Name, URI: artist.URI, Kind: "artist"}
}

func playlistItem(playlist spotifyapi.Playlist) SearchItem {
	return SearchItem{ID: playlist.ID, Name: playlist.Name, URI: playlist.URI, Subtitle: playlist.Owner.DisplayName, Kind: "playlist"}
}

// control runs a transport command on the active device, falling back to the preferred
// one when Spotify reports that nothing is active.
func (s *Service) control(ctx context.Context, run func(ctx context.Context, deviceID string) error) error {
	err := run(ctx, "")
	if spoterr.KindOf(err) == spoterr.KindNoActiveDevice {
		deviceID, resolveErr := s.resolvePlaybackDevice(ctx)
		if resolveErr != nil {
			return resolveErr
		}
		err = run(ctx, deviceID)
	}
	if err != nil {
		return err
	}
	s.invalidateQueueCache()
	return nil
}

func (s *Service) Pause(ctx context.Context) error  { return s.control(ctx, s.client.Pause) }
func (s *Service) Resume(ctx context.Context) error { return s.control(ctx, s.client.Resume) }
func (s *Service) Next(ctx context.Context) error   { return s.control(ctx, s.client.Next) }
func (s *Service) Prev(ctx context.Context) error   { return s.control(ctx, s.client.Previous) }

func (s *Service) SetVolume(ctx context.Context, percent int) error {
	if percent < 0 || percent > 100 {
		return errors.New("volume must be between 0 and 100")
	}
	return s.client.SetVolume(ctx, percent)
}

func (s *Service) Seek(ctx context.Context, position time.Duration) error {
	return s.client.Seek(ctx, max(0, position))
}

func (s *Service) SetShuffle(ctx context.Context, enabled bool) error {
	defer s.invalidateQueueCache()
	return s.client.SetShuffle(ctx, enabled)
}

func (s *Service) SetRepeat(ctx context.Context, mode RepeatMode) error {
	defer s.invalidateQueueCache()
	return s.client.SetRepeat(ctx, string(mode))
}

func (s *Service) GetPlaybackState(ctx context.Context) (PlaybackState, error) {
	state, err := s.client.GetPlaybackState(ctx)
	if err != nil {
		return PlaybackState{}, err
	}
	playback := PlaybackState{
		Device: Device{
			ID:       state.Device.ID,
			Name:     state.Device.Name,
			Type:     state.Device.Type,
			IsActive: state.Device.IsActive,
		},
		IsPlaying:        state.IsPlaying,
		Progress:         time.Duration(state.ProgressMS) * time.Millisecond,
		Duration:         time.Duration(state.Item.DurationMS) * time.Millisecond,
		ItemName:         state.Item.Name,
		ArtistName:       strings.Join(artistNames(state.Item.Artists), ", "),
		AlbumArtURL:      firstImageURL(state.Item.Album.Images),
		ItemURI:          state.Item.URI,
		ContextURI:       state.Context.URI,
		CurrentlyPlaying: state.CurrentlyPlayingType,
		Shuffle:          state.ShuffleState,
		Repeat:           RepeatMode(state.RepeatState),
	}
	if state.Device.SupportsVolume && state.Device.VolumePercent != nil {
		playback.HasVolume = true
		playback.Volume = *state.Device.VolumePercent
	}

	if nextItemName, nextArtistName, ok := s.getCachedQueue(playback.ItemURI, playback.Device.ID); ok {
		playback.NextItemName = nextItemName
		playback.NextArtistName = nextArtistName
	} else if s.queueFetchAllowed() {
		queue, err := s.client.GetQueue(ctx)
		if err != nil {
			s.deferQueueFetch(err)
		} else {
			if len(queue.Queue) > 0 {
				playback.NextItemName = queue.Queue[0].Name
				playback.NextArtistName = strings.Join(artistNames(queue.Queue[0].Artists), ", ")
			}
			s.storeQueueCache(playback.ItemURI, playback.Device.ID, playback.NextItemName, playback.NextArtistName)
		}
	}
	if playback.Device.ID != "" {
		s.observeDevice(playback.Device)
	}

	return playback, nil
}

func (s *Service) GetCurrentTrackDetails(ctx context.Context) (TrackDetails, error) {
	state, err := s.client.GetPlaybackState(ctx)
	if err != nil {
		return TrackDetails{}, err
	}

	trackID, err := currentTrackID(state)
	if err != nil {
		return TrackDetails{}, err
	}

	details := TrackDetails{
		Title:      state.Item.Name,
		Artists:    strings.Join(artistNames(state.Item.Artists), ", "),
		Album:      state.Item.Album.Name,
		DeviceName: state.Device.Name,
		TrackURI:   state.Item.URI,
		ContextURI: state.Context.URI,
		IsPlaying:  state.IsPlaying,
		Progress:   time.Duration(state.ProgressMS) * time.Millisecond,
		Duration:   time.Duration(state.Item.DurationMS) * time.Millisecond,
		Explicit:   state.Item.Explicit,
		Popularity: state.Item.Popularity,
	}

	features, err := s.client.GetAudioFeatures(ctx, trackID)
	if err != nil {
		// Audio features are a bonus that Spotify restricts for most apps; never let
		// them hide the details already in hand.
		details.AudioFeaturesNote = "Audio features unavailable for this Spotify app."
		return details, nil
	}

	details.AudioFeaturesAvailable = true
	details.Danceability = features.Danceability
	details.Energy = features.Energy
	details.Valence = features.Valence
	details.Acousticness = features.Acousticness
	details.Instrumentalness = features.Instrumentalness
	details.Liveness = features.Liveness
	details.Speechiness = features.Speechiness
	details.Tempo = features.Tempo
	details.Key = features.Key
	details.Mode = features.Mode
	details.TimeSignature = features.TimeSignature

	return details, nil
}

func (s *Service) ToggleLike(ctx context.Context) (bool, error) {
	state, err := s.client.GetPlaybackState(ctx)
	if err != nil {
		return false, err
	}

	trackID, err := currentTrackID(state)
	if err != nil {
		return false, err
	}
	saved, err := s.client.IsTrackSaved(ctx, trackID)
	if err != nil {
		return false, err
	}
	if saved {
		if err := s.client.RemoveSavedTrack(ctx, trackID); err != nil {
			return false, err
		}
		return false, nil
	}
	if err := s.client.SaveTrack(ctx, trackID); err != nil {
		return false, err
	}
	return true, nil
}

func currentTrackID(state *spotifyapi.PlaybackState) (string, error) {
	if state.Item.URI == "" || state.Item.Name == "" {
		return "", fmt.Errorf("nothing is currently playing")
	}
	if state.CurrentlyPlayingType != "" && state.CurrentlyPlayingType != "track" {
		return "", fmt.Errorf("current item is %q, not a track", state.CurrentlyPlayingType)
	}

	trackID, ok := spotifyTrackIDFromURI(state.Item.URI)
	if !ok {
		return "", fmt.Errorf("could not resolve track id from current item")
	}
	return trackID, nil
}

func spotifyTrackIDFromURI(uri string) (string, bool) {
	const prefix = "spotify:track:"
	if !strings.HasPrefix(uri, prefix) {
		return "", false
	}
	id := strings.TrimSpace(strings.TrimPrefix(uri, prefix))
	return id, id != ""
}

func (s *Service) ListDevices(ctx context.Context) ([]Device, error) {
	devices, err := s.client.Devices(ctx)
	if err != nil {
		return nil, err
	}
	return mapDevices(devices), nil
}

func (s *Service) SetDeviceByID(ctx context.Context, id string) error {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return err
	}

	for _, device := range devices {
		if device.ID == id {
			return s.selectAndTransfer(ctx, device)
		}
	}

	return fmt.Errorf("device %s was not found; run `spotui devices` or `spotui use` to pick another device", id)
}

func (s *Service) SetDeviceByName(ctx context.Context, substring string) (Device, error) {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return Device{}, err
	}

	match, err := bestDeviceMatch(devices, substring)
	if err != nil {
		return Device{}, err
	}

	return match, s.selectAndTransfer(ctx, match)
}

func (s *Service) LocalPlayerStatus(ctx context.Context) (LocalPlayerStatus, error) {
	status, err := s.local.Status(ctx)
	if err != nil {
		return LocalPlayerStatus{}, err
	}

	appStatus := LocalPlayerStatus{
		Unsupported:    !spotifyd.Supported,
		Enabled:        s.cfg.LocalPlayer.Enabled,
		Binary:         LocalPlayerBinary{Available: status.BinaryAvailable},
		Process:        LocalPlayerProcess{State: string(status.ProcessState)},
		ConfiguredName: status.DeviceName,
		Message:        LocalPlayerMessage{Text: status.Message},
		LogPath:        status.RuntimeFiles.LogPath,
	}

	if status.DeviceName != "" {
		if device, ok := findDeviceByName(status.DeviceName, s.mustListDevices(ctx)); ok {
			appStatus.Device = LocalPlayerDevice{ID: device.ID, Name: device.Name}
			if appStatus.Message.Text == "" {
				appStatus.Message = LocalPlayerMessage{Text: fmt.Sprintf("Local player available as %s", device.Name)}
			}
		}
	}

	return appStatus, nil
}

func (s *Service) StartLocalPlayer(ctx context.Context) error {
	if _, err := s.local.Start(ctx); err != nil {
		return err
	}

	device, err := s.waitForLocalPlayerDevice(ctx)
	if err != nil {
		return err
	}

	return s.selectDevice(device)
}

func (s *Service) StopLocalPlayer(ctx context.Context) error {
	return s.local.Stop(ctx)
}

func (s *Service) UseLocalPlayer(ctx context.Context) error {
	status, err := s.LocalPlayerStatus(ctx)
	if err != nil {
		return err
	}
	if status.Device.ID == "" {
		if err := s.StartLocalPlayer(ctx); err != nil {
			return err
		}
	} else if err := s.selectDevice(Device{ID: status.Device.ID, Name: status.Device.Name, Type: "Computer"}); err != nil {
		return err
	}
	preferredID, _ := s.devicePreferences()
	return s.transfer(ctx, preferredID)
}

func (s *Service) ResetLocalPlayer(ctx context.Context) error {
	if err := s.local.Reset(ctx); err != nil {
		return err
	}
	s.invalidateQueueCache()
	localName := s.cfg.LocalPlayer.DeviceName
	return s.updateConfig(func(cfg *config.Config) {
		cfg.PreferredDeviceID = ""
		if strings.EqualFold(cfg.LastUsedDevice.Name, localName) {
			cfg.LastUsedDevice = config.LastDevice{}
		}
	})
}

func (s *Service) resolvePlaybackDevice(ctx context.Context) (string, error) {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return "", err
	}
	if len(devices) == 0 {
		return "", s.noDeviceError(ctx)
	}
	preferredID, lastUsed := s.devicePreferences()
	if device, ok := findDeviceByID(devices, preferredID); ok {
		return device.ID, nil
	}
	if device, ok := findDeviceByID(devices, lastUsed.ID); ok {
		return device.ID, nil
	}
	if lastUsed.Name != "" {
		if device, err := bestDeviceMatch(devices, lastUsed.Name); err == nil {
			return device.ID, nil
		}
	}
	for _, device := range devices {
		if device.IsActive {
			return device.ID, nil
		}
	}
	return "", s.noDeviceError(ctx)
}

// resolveRef turns a last-search index, Spotify ID, URI, or open.spotify.com link into a URI.
func (s *Service) resolveRef(ref string, kind string) (string, error) {
	idx, err := strconv.Atoi(ref)
	if err != nil {
		return normalizePlayableRef(ref, kind)
	}
	results := s.lastSearchResults()
	items := map[string][]SearchItem{"track": results.Tracks, "album": results.Albums, "playlist": results.Playlists}[kind]
	if idx <= 0 || idx > len(items) {
		return "", fmt.Errorf("%s index %d is out of range for the last search", kind, idx)
	}
	if items[idx-1].URI == "" {
		return "", fmt.Errorf("%s %d is not available; run the search again", kind, idx)
	}
	return items[idx-1].URI, nil
}

func (s *Service) lastSearchResults() Results {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.lastSearchLoaded {
		return s.lastSearch
	}
	return resultsFromConfig(s.cfg.LastSearch)
}

func normalizePlayableRef(ref string, kind string) (string, error) {
	ref = strings.TrimSpace(ref)
	if link, err := url.Parse(ref); err == nil && link.Host == "open.spotify.com" {
		// Links look like /track/ID, optionally behind a locale such as /intl-de.
		parts := strings.Split(strings.Trim(link.Path, "/"), "/")
		if len(parts) < 2 {
			return "", fmt.Errorf("unrecognized Spotify link")
		}
		ref = "spotify:" + strings.Join(parts[len(parts)-2:], ":")
	}
	if !strings.HasPrefix(ref, "spotify:") {
		return fmt.Sprintf("spotify:%s:%s", kind, ref), nil
	}
	if !strings.HasPrefix(ref, "spotify:"+kind+":") {
		return "", fmt.Errorf("%s is not a %s", ref, kind)
	}
	return ref, nil
}

func mapResults(results *spotifyapi.SearchResults) Results {
	if results == nil {
		return Results{}
	}
	return Results{
		Tracks:    mapItems(results.Tracks, trackItem),
		Albums:    mapItems(results.Albums, albumItem),
		Artists:   mapItems(results.Artists, artistItem),
		Playlists: mapItems(results.Playlists, playlistItem),
	}
}

func mapDevices(devices []spotifyapi.Device) []Device {
	mapped := make([]Device, 0, len(devices))
	for _, device := range devices {
		mapped = append(mapped, Device{
			ID:       device.ID,
			Name:     device.Name,
			Type:     device.Type,
			IsActive: device.IsActive,
		})
	}
	return mapped
}

func resultsFromConfig(last config.LastSearch) Results {
	return Results{
		Tracks:    searchItemsFromConfig(last.Tracks),
		Albums:    searchItemsFromConfig(last.Albums),
		Playlists: searchItemsFromConfig(last.Playlists),
	}
}

func searchItemsFromConfig(items []config.SearchItem) []SearchItem {
	mapped := make([]SearchItem, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, SearchItem{
			ID:   item.ID,
			Name: item.Name,
			URI:  item.URI,
		})
	}
	return mapped
}

func searchItemsToConfig(items []SearchItem) []config.SearchItem {
	mapped := make([]config.SearchItem, 0, len(items))
	for _, item := range items {
		mapped = append(mapped, config.SearchItem{
			ID:   item.ID,
			Name: item.Name,
			URI:  item.URI,
		})
	}
	return mapped
}

func artistNames(artists []spotifyapi.Artist) []string {
	names := make([]string, 0, len(artists))
	for _, artist := range artists {
		if artist.Name != "" {
			names = append(names, artist.Name)
		}
	}
	return names
}

func firstImageURL(images []spotifyapi.Image) string {
	for _, image := range images {
		if image.URL != "" {
			return image.URL
		}
	}
	return ""
}

// updateConfig applies mutate to the in-memory config and to a fresh copy of the file on
// disk, so a long-running TUI never reverts changes made by the CLI or by hand.
func (s *Service) updateConfig(mutate func(*config.Config)) error {
	s.mu.Lock()
	mutate(s.cfg)
	s.mu.Unlock()

	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	onDisk, err := config.Load()
	if err != nil {
		return err
	}
	mutate(onDisk)
	return config.Save(onDisk)
}

func (s *Service) devicePreferences() (preferredID string, lastUsed config.LastDevice) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.PreferredDeviceID, s.cfg.LastUsedDevice
}

func (s *Service) selectDevice(device Device) error {
	s.invalidateQueueCache()
	return s.updateConfig(func(cfg *config.Config) {
		cfg.PreferredDeviceID = device.ID
		cfg.LastUsedDevice = lastDevice(device, true)
	})
}

func (s *Service) selectAndTransfer(ctx context.Context, device Device) error {
	if err := s.selectDevice(device); err != nil {
		return err
	}
	if device.IsActive {
		return nil
	}
	return s.transfer(ctx, device.ID)
}

// transfer moves playback to a device that has already been saved as preferred. Spotify
// answers "no active device" when there is no session to move, which is fine: the next
// play command starts on the preferred device.
func (s *Service) transfer(ctx context.Context, deviceID string) error {
	err := s.client.Transfer(ctx, deviceID)
	if err == nil || spoterr.KindOf(err) == spoterr.KindNoActiveDevice {
		return nil
	}
	return fmt.Errorf("device saved, but playback could not move to it: %w", err)
}

// observeDevice records the device seen while polling. It runs every couple of seconds,
// so it only touches the disk when the device actually changes.
func (s *Service) observeDevice(device Device) {
	_, last := s.devicePreferences()
	if last.ID == device.ID && last.Name == device.Name && last.Type == device.Type {
		return
	}
	_ = s.updateConfig(func(cfg *config.Config) { cfg.LastUsedDevice = lastDevice(device, false) })
}

func lastDevice(device Device, selected bool) config.LastDevice {
	return config.LastDevice{
		ID:       device.ID,
		Name:     device.Name,
		Type:     device.Type,
		SeenAt:   time.Now().UTC(),
		Selected: selected,
	}
}

func (s *Service) queueFetchAllowed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return !time.Now().Before(s.queueRetryAt)
}

// deferQueueFetch keeps a failing queue endpoint from being retried on every poll.
func (s *Service) deferQueueFetch(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queueRetryAt = time.Now().Add(max(30*time.Second, spoterr.RetryAfter(err)))
}

func (s *Service) getCachedQueue(trackURI string, deviceID string) (string, string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.queueCache.valid || s.queueCache.trackURI != trackURI || s.queueCache.deviceID != deviceID {
		return "", "", false
	}
	return s.queueCache.nextItemName, s.queueCache.nextArtistName, true
}

func (s *Service) storeQueueCache(trackURI string, deviceID string, nextItemName string, nextArtistName string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.queueCache = queueCache{
		trackURI:       trackURI,
		deviceID:       deviceID,
		nextItemName:   nextItemName,
		nextArtistName: nextArtistName,
		valid:          true,
	}
}

func (s *Service) invalidateQueueCache() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.queueCache = queueCache{}
}

func (s *Service) noDeviceError(ctx context.Context) error {
	if !spotifyd.Supported {
		return spoterr.New(spoterr.KindNoActiveDevice, "no available Spotify devices; open Spotify on desktop, mobile, or web")
	}
	status, err := s.LocalPlayerStatus(ctx)
	if err == nil && status.Binary.Available {
		return spoterr.New(spoterr.KindNoActiveDevice, "no active Spotify device found; run `spotui local use` to start the local spotifyd player")
	}
	return spoterr.New(spoterr.KindNoActiveDevice, "no available Spotify devices; open Spotify on desktop, mobile, web, or run `spotui local use`")
}

func (s *Service) waitForLocalPlayerDevice(ctx context.Context) (Device, error) {
	deadline := time.Now().Add(localPlayerDeviceTimeout)
	for {
		devices, err := s.ListDevices(ctx)
		if err == nil {
			status, statusErr := s.local.Status(ctx)
			if statusErr == nil {
				if device, ok := findDeviceByName(status.DeviceName, devices); ok {
					return device, nil
				}
				preferredID, _ := s.devicePreferences()
				if device, ok := findDeviceByID(devices, preferredID); ok && strings.EqualFold(device.Name, status.DeviceName) {
					return device, nil
				}
			}
		}
		if time.Now().After(deadline) {
			return Device{}, fmt.Errorf("spotifyd started but did not appear as a Spotify device within %s", localPlayerDeviceTimeout)
		}

		select {
		case <-ctx.Done():
			return Device{}, ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
	}
}

func (s *Service) mustListDevices(ctx context.Context) []Device {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return nil
	}
	return devices
}

func findDeviceByID(devices []Device, id string) (Device, bool) {
	if id == "" {
		return Device{}, false
	}
	for _, device := range devices {
		if device.ID == id {
			return device, true
		}
	}
	return Device{}, false
}

func findDeviceByName(name string, devices []Device) (Device, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Device{}, false
	}
	for _, device := range devices {
		if strings.EqualFold(device.Name, name) {
			return device, true
		}
	}
	return Device{}, false
}

func bestDeviceMatch(devices []Device, needle string) (Device, error) {
	needle = strings.TrimSpace(needle)
	if needle == "" {
		return Device{}, fmt.Errorf("device name is required")
	}

	lowerNeedle := strings.ToLower(needle)
	exact := make([]Device, 0, 1)
	substrings := make([]Device, 0)
	for _, device := range devices {
		lowerName := strings.ToLower(device.Name)
		switch {
		case lowerName == lowerNeedle:
			exact = append(exact, device)
		case strings.Contains(lowerName, lowerNeedle):
			substrings = append(substrings, device)
		}
	}

	if len(exact) == 1 {
		return exact[0], nil
	}
	if len(exact) > 1 {
		return Device{}, fmt.Errorf("multiple devices matched %q: %s", needle, joinDeviceNames(exact))
	}
	if len(substrings) == 1 {
		return substrings[0], nil
	}
	if len(substrings) > 1 {
		return Device{}, fmt.Errorf("multiple devices matched %q: %s", needle, joinDeviceNames(substrings))
	}

	targets := make([]string, 0, len(devices))
	for _, device := range devices {
		targets = append(targets, device.Name)
	}
	matches := fuzzy.Find(needle, targets)
	if len(matches) == 0 {
		return Device{}, fmt.Errorf("no device matched %q", needle)
	}
	if len(matches) > 1 && matches[0].Score == matches[1].Score {
		return Device{}, fmt.Errorf("multiple devices matched %q: %s", needle, joinDeviceNames([]Device{
			devices[matches[0].Index],
			devices[matches[1].Index],
		}))
	}
	return devices[matches[0].Index], nil
}

func joinDeviceNames(devices []Device) string {
	names := make([]string, 0, len(devices))
	for _, device := range devices {
		names = append(names, fmt.Sprintf("%s (%s)", device.Name, device.ID))
	}
	return strings.Join(names, ", ")
}
