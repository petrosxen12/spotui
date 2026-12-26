package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/petrosxen12/spotui/internal/config"
	spotifyapi "github.com/petrosxen12/spotui/internal/spotify"
	"github.com/petrosxen12/spotui/internal/spotifyd"
)

func TestBestDeviceMatchPrefersFuzzyFallback(t *testing.T) {
	devices := []Device{
		{Name: "Kitchen Speaker", ID: "kitchen"},
		{Name: "Desk Headphones", ID: "desk"},
	}

	match, err := bestDeviceMatch(devices, "kithn")
	if err != nil {
		t.Fatalf("bestDeviceMatch returned error: %v", err)
	}
	if match.ID != "kitchen" {
		t.Fatalf("expected kitchen device, got %q", match.ID)
	}
}

func TestBestDeviceMatchRejectsAmbiguousSubstring(t *testing.T) {
	devices := []Device{
		{Name: "Living Room", ID: "one"},
		{Name: "Living Room TV", ID: "two"},
	}

	_, err := bestDeviceMatch(devices, "living")
	if err == nil {
		t.Fatal("expected ambiguous match error")
	}
}

func TestFindDeviceByID(t *testing.T) {
	devices := []Device{{ID: "abc", Name: "Office"}}
	match, ok := findDeviceByID(devices, "abc")
	if !ok {
		t.Fatal("expected device to be found")
	}
	if match.Name != "Office" {
		t.Fatalf("unexpected device %+v", match)
	}
}

func TestGetPlaybackStateReusesQueueWhileTrackAndDeviceAreUnchanged(t *testing.T) {
	cfg := testConfig(t)

	var mu sync.Mutex
	playerCalls := 0
	queueCalls := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		switch r.URL.Path {
		case "/v1/me/player":
			playerCalls++
			writeJSON(t, w, map[string]any{
				"device": map[string]any{
					"id":        "device-1",
					"name":      "Desk Speakers",
					"type":      "Computer",
					"is_active": true,
				},
				"is_playing":             true,
				"progress_ms":            1000,
				"currently_playing_type": "track",
				"context":                map[string]any{"uri": "spotify:playlist:mix"},
				"item": map[string]any{
					"name":        "Track One",
					"uri":         "spotify:track:one",
					"duration_ms": 200000,
					"artists":     []map[string]any{{"name": "Artist One"}},
					"album":       map[string]any{"images": []map[string]any{{"url": "https://img/one"}}},
				},
			})
		case "/v1/me/player/queue":
			queueCalls++
			writeJSON(t, w, map[string]any{
				"currently_playing": map[string]any{"name": "Track One", "uri": "spotify:track:one"},
				"queue": []map[string]any{{
					"name":    "Track Two",
					"uri":     "spotify:track:two",
					"artists": []map[string]any{{"name": "Artist Two"}},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := &Service{
		cfg:    cfg,
		client: spotifyapi.NewClient(cfg, staticTokenSource{}),
		local:  stubLocalPlayerManager{},
	}

	restoreTransport := rewriteSpotifyAPI(t, server.URL)
	defer restoreTransport()

	first, err := service.GetPlaybackState(context.Background())
	if err != nil {
		t.Fatalf("first GetPlaybackState() error = %v", err)
	}
	second, err := service.GetPlaybackState(context.Background())
	if err != nil {
		t.Fatalf("second GetPlaybackState() error = %v", err)
	}

	if first.NextItemName != "Track Two" || first.NextArtistName != "Artist Two" {
		t.Fatalf("first playback next item = %q / %q, want Track Two / Artist Two", first.NextItemName, first.NextArtistName)
	}
	if second.NextItemName != "Track Two" || second.NextArtistName != "Artist Two" {
		t.Fatalf("second playback next item = %q / %q, want cached Track Two / Artist Two", second.NextItemName, second.NextArtistName)
	}

	mu.Lock()
	defer mu.Unlock()
	if playerCalls != 2 {
		t.Fatalf("/me/player calls = %d, want 2", playerCalls)
	}
	if queueCalls != 1 {
		t.Fatalf("/me/player/queue calls = %d, want 1", queueCalls)
	}
}

func TestGetPlaybackStateRefetchesQueueWhenTrackChanges(t *testing.T) {
	cfg := testConfig(t)

	var mu sync.Mutex
	playerCalls := 0
	queueCalls := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		switch r.URL.Path {
		case "/v1/me/player":
			playerCalls++
			trackURI := "spotify:track:one"
			trackName := "Track One"
			nextName := "Track Two"
			nextArtist := "Artist Two"
			if playerCalls > 1 {
				trackURI = "spotify:track:three"
				trackName = "Track Three"
				nextName = "Track Four"
				nextArtist = "Artist Four"
			}
			writeJSON(t, w, map[string]any{
				"device": map[string]any{
					"id":        "device-1",
					"name":      "Desk Speakers",
					"type":      "Computer",
					"is_active": true,
				},
				"is_playing":             true,
				"progress_ms":            1000,
				"currently_playing_type": "track",
				"context":                map[string]any{"uri": "spotify:playlist:mix"},
				"item": map[string]any{
					"name":        trackName,
					"uri":         trackURI,
					"duration_ms": 200000,
					"artists":     []map[string]any{{"name": "Artist One"}},
					"album":       map[string]any{"images": []map[string]any{{"url": "https://img/one"}}},
				},
			})
			_ = nextName
			_ = nextArtist
		case "/v1/me/player/queue":
			queueCalls++
			nextName := "Track Two"
			nextArtist := "Artist Two"
			if queueCalls > 1 {
				nextName = "Track Four"
				nextArtist = "Artist Four"
			}
			writeJSON(t, w, map[string]any{
				"currently_playing": map[string]any{"name": "Current", "uri": "spotify:track:current"},
				"queue": []map[string]any{{
					"name":    nextName,
					"uri":     "spotify:track:next",
					"artists": []map[string]any{{"name": nextArtist}},
				}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := &Service{
		cfg:    cfg,
		client: spotifyapi.NewClient(cfg, staticTokenSource{}),
		local:  stubLocalPlayerManager{},
	}

	restoreTransport := rewriteSpotifyAPI(t, server.URL)
	defer restoreTransport()

	first, err := service.GetPlaybackState(context.Background())
	if err != nil {
		t.Fatalf("first GetPlaybackState() error = %v", err)
	}
	second, err := service.GetPlaybackState(context.Background())
	if err != nil {
		t.Fatalf("second GetPlaybackState() error = %v", err)
	}

	if first.NextItemName != "Track Two" {
		t.Fatalf("first NextItemName = %q, want Track Two", first.NextItemName)
	}
	if second.NextItemName != "Track Four" {
		t.Fatalf("second NextItemName = %q, want Track Four", second.NextItemName)
	}

	mu.Lock()
	defer mu.Unlock()
	if playerCalls != 2 {
		t.Fatalf("/me/player calls = %d, want 2", playerCalls)
	}
	if queueCalls != 2 {
		t.Fatalf("/me/player/queue calls = %d, want 2", queueCalls)
	}
}

func TestGetCurrentTrackDetailsFetchesAudioFeatures(t *testing.T) {
	cfg := testConfig(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/me/player":
			writeJSON(t, w, map[string]any{
				"device": map[string]any{
					"id":        "device-1",
					"name":      "Desk Speakers",
					"type":      "Computer",
					"is_active": true,
				},
				"is_playing":             true,
				"progress_ms":            42000,
				"currently_playing_type": "track",
				"context":                map[string]any{"uri": "spotify:playlist:mix"},
				"item": map[string]any{
					"name":        "Track One",
					"uri":         "spotify:track:one",
					"duration_ms": 200000,
					"explicit":    true,
					"popularity":  87,
					"artists":     []map[string]any{{"name": "Artist One"}},
					"album": map[string]any{
						"name":   "Album One",
						"images": []map[string]any{{"url": "https://img/one"}},
					},
				},
			})
		case "/v1/audio-features/one":
			writeJSON(t, w, map[string]any{
				"danceability":     0.81,
				"energy":           0.72,
				"valence":          0.64,
				"acousticness":     0.12,
				"instrumentalness": 0.01,
				"liveness":         0.09,
				"speechiness":      0.05,
				"tempo":            123.9,
				"key":              9,
				"mode":             1,
				"time_signature":   4,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := &Service{
		cfg:    cfg,
		client: spotifyapi.NewClient(cfg, staticTokenSource{}),
		local:  stubLocalPlayerManager{},
	}

	restoreTransport := rewriteSpotifyAPI(t, server.URL)
	defer restoreTransport()

	details, err := service.GetCurrentTrackDetails(context.Background())
	if err != nil {
		t.Fatalf("GetCurrentTrackDetails() error = %v", err)
	}
	if details.Title != "Track One" {
		t.Fatalf("Title = %q, want Track One", details.Title)
	}
	if details.Album != "Album One" {
		t.Fatalf("Album = %q, want Album One", details.Album)
	}
	if details.Artists != "Artist One" {
		t.Fatalf("Artists = %q, want Artist One", details.Artists)
	}
	if details.DeviceName != "Desk Speakers" {
		t.Fatalf("DeviceName = %q, want Desk Speakers", details.DeviceName)
	}
	if details.Danceability != 0.81 {
		t.Fatalf("Danceability = %v, want 0.81", details.Danceability)
	}
	if details.Popularity != 87 {
		t.Fatalf("Popularity = %d, want 87", details.Popularity)
	}
	if !details.Explicit {
		t.Fatal("expected Explicit to be true")
	}
	if !details.AudioFeaturesAvailable {
		t.Fatal("expected AudioFeaturesAvailable to be true")
	}
}

func TestGetCurrentTrackDetailsFallsBackWhenAudioFeaturesForbidden(t *testing.T) {
	cfg := testConfig(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/me/player":
			writeJSON(t, w, map[string]any{
				"device": map[string]any{
					"id":        "device-1",
					"name":      "Desk Speakers",
					"type":      "Computer",
					"is_active": true,
				},
				"is_playing":             true,
				"progress_ms":            42000,
				"currently_playing_type": "track",
				"context":                map[string]any{"uri": "spotify:playlist:mix"},
				"item": map[string]any{
					"name":        "Track One",
					"uri":         "spotify:track:one",
					"duration_ms": 200000,
					"explicit":    true,
					"popularity":  87,
					"artists":     []map[string]any{{"name": "Artist One"}},
					"album": map[string]any{
						"name":   "Album One",
						"images": []map[string]any{{"url": "https://img/one"}},
					},
				},
			})
		case "/v1/audio-features/one":
			w.WriteHeader(http.StatusForbidden)
			writeJSON(t, w, map[string]any{
				"error": map[string]any{
					"status":  http.StatusForbidden,
					"message": "audio features access restricted",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	service := &Service{
		cfg:    cfg,
		client: spotifyapi.NewClient(cfg, staticTokenSource{}),
		local:  stubLocalPlayerManager{},
	}

	restoreTransport := rewriteSpotifyAPI(t, server.URL)
	defer restoreTransport()

	details, err := service.GetCurrentTrackDetails(context.Background())
	if err != nil {
		t.Fatalf("GetCurrentTrackDetails() error = %v", err)
	}
	if details.Title != "Track One" {
		t.Fatalf("Title = %q, want Track One", details.Title)
	}
	if details.AudioFeaturesAvailable {
		t.Fatal("expected AudioFeaturesAvailable to be false")
	}
	if details.AudioFeaturesNote == "" {
		t.Fatal("expected AudioFeaturesNote to be set")
	}
}

func TestToggleLikeUpdatesCurrentTrackSavedState(t *testing.T) {
	tests := []struct {
		name           string
		initiallySaved bool
		wantLiked      bool
		wantMethod     string
	}{
		{name: "save unsaved track", initiallySaved: false, wantLiked: true, wantMethod: http.MethodPut},
		{name: "remove saved track", initiallySaved: true, wantLiked: false, wantMethod: http.MethodDelete},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testConfig(t)
			mutationCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/me/player":
					writeJSON(t, w, map[string]any{
						"currently_playing_type": "track",
						"item": map[string]any{
							"name": "Track One",
							"uri":  "spotify:track:track-1",
						},
					})
				case "/v1/me/library/contains":
					if got := r.URL.Query().Get("uris"); got != "spotify:track:track-1" {
						t.Fatalf("contains uris = %q, want spotify:track:track-1", got)
					}
					writeJSON(t, w, []bool{tt.initiallySaved})
				case "/v1/me/library":
					mutationCalls++
					if r.Method != tt.wantMethod {
						t.Fatalf("mutation method = %q, want %q", r.Method, tt.wantMethod)
					}
					if got := r.URL.Query().Get("uris"); got != "spotify:track:track-1" {
						t.Fatalf("mutation uris = %q, want spotify:track:track-1", got)
					}
					w.WriteHeader(http.StatusOK)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			service := &Service{
				cfg:    cfg,
				client: spotifyapi.NewClient(cfg, staticTokenSource{}),
				local:  stubLocalPlayerManager{},
			}
			restoreTransport := rewriteSpotifyAPI(t, server.URL)
			defer restoreTransport()

			liked, err := service.ToggleLike(context.Background())
			if err != nil {
				t.Fatalf("ToggleLike() error = %v", err)
			}
			if liked != tt.wantLiked {
				t.Fatalf("ToggleLike() liked = %v, want %v", liked, tt.wantLiked)
			}
			if mutationCalls != 1 {
				t.Fatalf("mutation calls = %d, want 1", mutationCalls)
			}
		})
	}
}

func TestToggleLikeRejectsNonTrackCurrentItem(t *testing.T) {
	cfg := testConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me/player" {
			t.Fatalf("unexpected request path %q", r.URL.Path)
		}
		writeJSON(t, w, map[string]any{
			"currently_playing_type": "episode",
			"item": map[string]any{
				"name": "Episode One",
				"uri":  "spotify:episode:episode-1",
			},
		})
	}))
	defer server.Close()

	service := &Service{
		cfg:    cfg,
		client: spotifyapi.NewClient(cfg, staticTokenSource{}),
		local:  stubLocalPlayerManager{},
	}
	restoreTransport := rewriteSpotifyAPI(t, server.URL)
	defer restoreTransport()

	_, err := service.ToggleLike(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not a track") {
		t.Fatalf("ToggleLike() error = %v, want non-track error", err)
	}
}

func TestPollingPersistsDeviceOnceAndKeepsExternalConfigChanges(t *testing.T) {
	service := newPollingTestService(t)
	if _, err := service.GetPlaybackState(context.Background()); err != nil {
		t.Fatal(err)
	}
	path, err := config.ConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.GetPlaybackState(context.Background()); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("an unchanged device rewrote config.json")
	}

	external, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	external.PreferredDeviceID = "chosen-from-cli"
	if err := config.Save(external); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Search(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.PreferredDeviceID != "chosen-from-cli" || saved.LastSearch.Query != "x" {
		t.Fatalf("saved config = %+v, want both changes kept", saved)
	}
}

func TestPollingAndSearchingConcurrentlyIsSafe(t *testing.T) {
	service := newPollingTestService(t)
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, _ = service.GetPlaybackState(context.Background())
		}()
		go func() {
			defer wg.Done()
			_, _ = service.Search(context.Background(), "x")
		}()
	}
	wg.Wait()
}

func newPollingTestService(t *testing.T) *Service {
	t.Helper()
	cfg := testConfig(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/me/player" {
			writeJSON(t, w, map[string]any{"device": map[string]any{"id": "device-1", "name": "Desk"}, "is_playing": true})
			return
		}
		writeJSON(t, w, map[string]any{})
	}))
	t.Cleanup(server.Close)
	t.Cleanup(rewriteSpotifyAPI(t, server.URL))
	return &Service{cfg: cfg, client: spotifyapi.NewClient(cfg, staticTokenSource{}), local: stubLocalPlayerManager{}}
}

func TestPauseTargetsActiveDeviceThenFallsBackToPreferred(t *testing.T) {
	for _, active := range []bool{true, false} {
		cfg := testConfig(t)
		cfg.PreferredDeviceID = "preferred"
		var targets []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/me/player/devices" {
				writeJSON(t, w, map[string]any{"devices": []map[string]any{{"id": "preferred", "name": "Desk"}}})
				return
			}
			target := r.URL.Query().Get("device_id")
			targets = append(targets, target)
			if target == "" && !active {
				http.NotFound(w, r)
			}
		}))
		restore := rewriteSpotifyAPI(t, server.URL)
		service := &Service{cfg: cfg, client: spotifyapi.NewClient(cfg, staticTokenSource{}), local: stubLocalPlayerManager{}}
		err := service.Pause(context.Background())
		restore()
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "", false: ",preferred"}[active]; strings.Join(targets, ",") != want {
			t.Errorf("active=%v: targets = %q, want %q", active, targets, want)
		}
	}
}

func TestSelectingDeviceMovesPlayback(t *testing.T) {
	cfg := testConfig(t)
	var transferred []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body struct {
				DeviceIDs []string `json:"device_ids"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			transferred = body.DeviceIDs
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(t, w, map[string]any{"devices": []map[string]any{{"id": "k", "name": "Kitchen"}}})
	}))
	defer server.Close()
	defer rewriteSpotifyAPI(t, server.URL)()
	service := &Service{cfg: cfg, client: spotifyapi.NewClient(cfg, staticTokenSource{}), local: stubLocalPlayerManager{}}

	if _, err := service.SetDeviceByName(context.Background(), "kit"); err != nil {
		t.Fatal(err)
	}
	if len(transferred) != 1 || transferred[0] != "k" || cfg.PreferredDeviceID != "k" {
		t.Fatalf("transferred = %v, preferred = %q; want k", transferred, cfg.PreferredDeviceID)
	}
}

func TestNormalizePlayableRef(t *testing.T) {
	for ref, want := range map[string]string{
		"abc":                 "spotify:track:abc",
		"spotify:track:abc":   "spotify:track:abc",
		"spotify:episode:abc": "",
		"https://open.spotify.com/track/abc?si=x":        "spotify:track:abc",
		"https://open.spotify.com/intl-de/track/abc":     "spotify:track:abc",
		"https://open.spotify.com/playlist/abc?si=share": "",
		"https://open.spotify.com/":                      "",
	} {
		got, err := normalizePlayableRef(ref, "track")
		if got != want || (err != nil) != (want == "") {
			t.Errorf("normalizePlayableRef(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
}

func TestMapItemsDropsUnavailableItems(t *testing.T) {
	items := mapItems([]spotifyapi.Album{{}, {Name: "Discovery", URI: "spotify:album:1", ReleaseDate: "2001-03-12", Artists: []spotifyapi.Artist{{Name: "Daft Punk"}}}}, albumItem)
	if len(items) != 1 || items[0].Subtitle != "Daft Punk · 2001" {
		t.Fatalf("items = %+v", items)
	}
}

// spotifyd rejects plain track lists, so the track is played from within its album.
func TestPlayFallsBackToAlbumWhenPlayerRejectsTrackList(t *testing.T) {
	cfg := testConfig(t)
	var plays []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/devices"):
			_, _ = io.WriteString(w, `{"devices":[{"id":"d","name":"spotui","is_active":true}]}`)
		case strings.HasSuffix(r.URL.Path, "/tracks/t1"):
			_, _ = io.WriteString(w, `{"uri":"spotify:track:t1","album":{"uri":"spotify:album:a1"}}`)
		default:
			body, _ := io.ReadAll(r.Body)
			plays = append(plays, string(body))
			if strings.Contains(string(body), "uris") {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, `{"error":{"status":403,"message":"Player command failed: Restriction violated","reason":"UNKNOWN"}}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	defer rewriteSpotifyAPI(t, server.URL)()
	service := &Service{cfg: cfg, client: spotifyapi.NewClient(cfg, staticTokenSource{}), local: stubLocalPlayerManager{}}

	if err := service.PlayTrack(context.Background(), "t1"); err != nil {
		t.Fatal(err)
	}
	want := `{"context_uri":"spotify:album:a1","offset":{"uri":"spotify:track:t1"}}`
	if len(plays) != 2 || plays[1] != want {
		t.Fatalf("plays = %v, want the second to be %s", plays, want)
	}
}

type staticTokenSource struct{}

func (staticTokenSource) ValidAccessToken(context.Context) (string, error) {
	return "test-token", nil
}

type stubLocalPlayerManager struct{}

func (stubLocalPlayerManager) Status(context.Context) (spotifyd.Status, error) {
	panic("unexpected Status call")
}

func (stubLocalPlayerManager) Start(context.Context) (spotifyd.Status, error) {
	panic("unexpected Start call")
}

func (stubLocalPlayerManager) Stop(context.Context) error {
	panic("unexpected Stop call")
}

func (stubLocalPlayerManager) Reset(context.Context) error {
	panic("unexpected Reset call")
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()

	dir := t.TempDir()
	if err := os.Setenv("XDG_CONFIG_HOME", dir); err != nil {
		t.Fatalf("set XDG_CONFIG_HOME: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Unsetenv("XDG_CONFIG_HOME")
	})

	return &config.Config{
		ClientID:    "test-client",
		RedirectURI: config.DefaultRedirectURI,
		LocalPlayer: config.DefaultLocalPlayerConfig(),
	}
}

func rewriteSpotifyAPI(t *testing.T, rawURL string) func() {
	t.Helper()

	serverURL, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}

	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		if clone.URL.Host == "api.spotify.com" && clone.URL.Scheme == "https" {
			clone.URL.Scheme = serverURL.Scheme
			clone.URL.Host = serverURL.Host
		}
		return previous.RoundTrip(clone)
	})

	return func() {
		http.DefaultTransport = previous
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func writeJSON(t *testing.T, w http.ResponseWriter, payload any) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Fatalf("encode JSON response: %v", err)
	}
}
