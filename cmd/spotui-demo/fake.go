package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object = map[string]any

type track struct {
	id, name, artist string
	seconds          int
	album            int
}

// Every name here is invented.
var (
	albums = []struct {
		name, artist, year string
		art                color.RGBA
	}{
		{"Night Drive", "Paper Lanterns", "2024", color.RGBA{0xc9, 0x5f, 0x4a, 0xff}},
		{"Slow Tide", "Harbour Lights", "2022", color.RGBA{0x3f, 0x8f, 0xb8, 0xff}},
		{"Greenhouse", "Moss & Fern", "2023", color.RGBA{0x9a, 0x6c, 0xc4, 0xff}},
	}
	tracks = []track{
		{"t1", "Night Drive", "Paper Lanterns", 214, 0},
		{"t2", "Streetlight Waltz", "Paper Lanterns", 187, 0},
		{"t3", "Last Train Home", "Paper Lanterns", 242, 0},
		{"t4", "Slow Tide", "Harbour Lights", 256, 1},
		{"t5", "Driftwood", "Harbour Lights", 201, 1},
		{"t6", "Saltwater", "Harbour Lights", 233, 1},
		{"t7", "Greenhouse", "Moss & Fern", 198, 2},
		{"t8", "Rain on Glass", "Moss & Fern", 221, 2},
		{"t9", "Fernsong", "Moss & Fern", 176, 2},
	}
	playlists = []struct {
		name  string
		order []int
	}{
		{"Evening Commute", []int{3, 7, 1, 5, 8, 0, 4}},
		{"Deep Focus", []int{6, 4, 8, 3, 7}},
		{"Sunday Kitchen", []int{1, 8, 5, 2, 6}},
	}
)

type fakeSpotify struct {
	mu       sync.Mutex
	order    []int // tracks in the current context
	position int
	queued   []int
	playing  bool
	progress time.Duration
	syncedAt time.Time
	volume   int
	shuffle  bool
	repeat   string
	device   string
	saved    map[string]bool
}

func newFakeSpotify() *fakeSpotify {
	return &fakeSpotify{
		order: []int{4, 5}, playing: true, progress: 48 * time.Second, syncedAt: time.Now(),
		volume: 40, repeat: "off", device: "desk", saved: map[string]bool{},
	}
}

func (f *fakeSpotify) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.URL.Host == "art.invalid" {
		return respond(http.StatusOK, art(r.URL.Path)), nil
	}
	payload := f.handle(r)
	if payload == nil {
		return respond(http.StatusNoContent, nil), nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return respond(http.StatusOK, body), nil
}

func respond(status int, body []byte) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}
}

func (f *fakeSpotify) handle(r *http.Request) any {
	path, query := strings.TrimPrefix(r.URL.Path, "/v1"), r.URL.Query()
	if f.playing {
		f.progress += time.Since(f.syncedAt)
	}
	f.syncedAt = time.Now()

	switch path {
	case "/me":
		return object{"id": "demo", "display_name": "demo"}
	case "/me/player":
		if r.Method == http.MethodPut {
			var body struct {
				DeviceIDs []string `json:"device_ids"`
			}
			if json.NewDecoder(r.Body).Decode(&body) == nil && len(body.DeviceIDs) > 0 {
				f.device = body.DeviceIDs[0]
			}
			return nil
		}
		return f.playback()
	case "/me/player/devices":
		return object{"devices": []object{f.deviceObject("desk"), f.deviceObject("kitchen"), f.deviceObject("phone")}}
	case "/me/player/queue":
		if r.Method == http.MethodPost {
			f.queued = append(f.queued, trackIndex(query.Get("uri")))
			return nil
		}
		upcoming := append(slices.Clone(f.queued), f.order[f.position+1:]...)
		return object{"queue": trackObjects(upcoming)}
	case "/me/player/play":
		f.play(r)
		return nil
	case "/me/player/pause":
		f.playing = false
		return nil
	case "/me/player/next":
		f.skip()
		return nil
	case "/me/player/previous":
		f.position, f.progress = max(0, f.position-1), 0
		return nil
	case "/me/player/volume":
		f.volume, _ = strconv.Atoi(query.Get("volume_percent"))
		return nil
	case "/me/player/seek":
		ms, _ := strconv.Atoi(query.Get("position_ms"))
		f.progress = time.Duration(ms) * time.Millisecond
		return nil
	case "/me/player/shuffle":
		f.shuffle = query.Get("state") == "true"
		return nil
	case "/me/player/repeat":
		f.repeat = query.Get("state")
		return nil
	case "/me/player/recently-played", "/me/tracks":
		var items []object
		for index := range tracks {
			items = append(items, object{"track": trackObject(index)})
		}
		return object{"items": items}
	case "/me/library/contains":
		return []bool{f.saved[query.Get("uris")]}
	case "/me/library":
		f.saved[query.Get("uris")] = r.Method == http.MethodPut
		return nil
	case "/me/playlists":
		return object{"items": playlistObjects()}
	case "/search":
		return search(query.Get("q"))
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 3 {
		index, _ := strconv.Atoi(strings.TrimLeft(parts[1], "pla"))
		switch parts[0] {
		case "playlists":
			var items []object
			for _, item := range trackObjects(playlists[index].order) {
				items = append(items, object{"item": item})
			}
			return object{"items": items}
		case "albums":
			return object{"items": trackObjects(albumTracks(index))}
		case "artists":
			return object{"items": []object{albumObject(index)}}
		}
	}
	return object{}
}

func (f *fakeSpotify) play(r *http.Request) {
	var body struct {
		ContextURI string   `json:"context_uri"`
		URIs       []string `json:"uris"`
		Offset     struct {
			URI string `json:"uri"`
		} `json:"offset"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if device := r.URL.Query().Get("device_id"); device != "" {
		f.device = device
	}
	f.playing = true

	order := []int{}
	for _, uri := range body.URIs {
		order = append(order, trackIndex(uri))
	}
	id := body.ContextURI[strings.LastIndex(body.ContextURI, ":")+1:]
	index, _ := strconv.Atoi(strings.TrimLeft(id, "pla"))
	switch {
	case strings.HasPrefix(body.ContextURI, "spotify:playlist:"):
		order = playlists[index].order
	case body.ContextURI != "":
		order = albumTracks(index)
	}
	if len(order) == 0 {
		return // resume
	}
	f.order, f.position, f.progress = order, 0, 0
	if body.Offset.URI != "" {
		f.position = max(0, slices.Index(order, trackIndex(body.Offset.URI)))
	}
}

func (f *fakeSpotify) skip() {
	f.progress = 0
	if len(f.queued) > 0 {
		f.order = slices.Insert(slices.Clone(f.order), f.position+1, f.queued[0])
		f.queued = f.queued[1:]
	}
	f.position = min(f.position+1, len(f.order)-1)
}

func (f *fakeSpotify) playback() object {
	current := f.order[f.position]
	return object{
		"device": f.deviceObject(f.device), "is_playing": f.playing, "progress_ms": f.progress.Milliseconds(),
		"shuffle_state": f.shuffle, "repeat_state": f.repeat, "currently_playing_type": "track",
		"item": trackObject(current),
	}
}

func (f *fakeSpotify) deviceObject(id string) object {
	names := map[string][2]string{"desk": {"Desk Speakers", "Computer"}, "kitchen": {"Kitchen", "Speaker"}, "phone": {"Phone", "Smartphone"}}
	return object{
		"id": id, "name": names[id][0], "type": names[id][1], "is_active": id == f.device,
		"volume_percent": f.volume, "supports_volume": true,
	}
}

func trackIndex(uri string) int {
	return max(0, slices.IndexFunc(tracks, func(t track) bool { return strings.HasSuffix(uri, ":"+t.id) }))
}

func albumTracks(album int) []int {
	var indexes []int
	for index, t := range tracks {
		if t.album == album {
			indexes = append(indexes, index)
		}
	}
	return indexes
}

func trackObjects(indexes []int) []object {
	items := []object{}
	for _, index := range indexes {
		items = append(items, trackObject(index))
	}
	return items
}

func trackObject(index int) object {
	t := tracks[index]
	return object{
		"id": t.id, "name": t.name, "uri": "spotify:track:" + t.id, "duration_ms": t.seconds * 1000,
		"artists": []object{{"name": t.artist}}, "album": albumObject(t.album),
	}
}

func albumObject(index int) object {
	a, id := albums[index], strconv.Itoa(index)
	return object{
		"id": "l" + id, "name": a.name, "uri": "spotify:album:l" + id, "release_date": a.year,
		"artists": []object{{"name": a.artist}}, "images": []object{{"url": "https://art.invalid/" + id}},
	}
}

func playlistObjects() []object {
	var items []object
	for index, p := range playlists {
		id := "p" + strconv.Itoa(index)
		items = append(items, object{"id": id, "name": p.name, "uri": "spotify:playlist:" + id, "owner": object{"display_name": "demo"}})
	}
	return items
}

func search(query string) object {
	matches := func(values ...string) bool {
		return strings.Contains(strings.ToLower(strings.Join(values, " ")), strings.ToLower(query))
	}
	found, foundAlbums, foundArtists := []object{}, []object{}, []object{}
	for index, t := range tracks {
		if matches(t.name, t.artist) {
			found = append(found, trackObject(index))
		}
	}
	for index, a := range albums {
		if matches(a.name, a.artist) {
			id := "a" + strconv.Itoa(index)
			foundAlbums = append(foundAlbums, albumObject(index))
			foundArtists = append(foundArtists, object{"id": id, "name": a.artist, "uri": "spotify:artist:" + id})
		}
	}
	return object{
		"tracks": object{"items": found}, "albums": object{"items": foundAlbums},
		"artists": object{"items": foundArtists}, "playlists": object{"items": []object{}},
	}
}

func art(path string) []byte {
	index, _ := strconv.Atoi(strings.Trim(path, "/"))
	picture := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(albums[index].art), image.Point{}, draw.Src)
	var buffer bytes.Buffer
	_ = png.Encode(&buffer, picture)
	return buffer.Bytes()
}
