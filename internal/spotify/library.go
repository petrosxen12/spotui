package spotify

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// Page sizes are the maximums Spotify allows for each endpoint.
const (
	libraryPageSize      = 50
	playlistItemPageSize = 100
	artistAlbumPageSize  = 10
)

type Track struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	URI     string   `json:"uri"`
	Artists []Artist `json:"artists"`
	Album   struct {
		URI string `json:"uri"`
	} `json:"album"`
}

type Album struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URI         string   `json:"uri"`
	ReleaseDate string   `json:"release_date"`
	Artists     []Artist `json:"artists"`
}

type Playlist struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URI   string `json:"uri"`
	Owner struct {
		DisplayName string `json:"display_name"`
	} `json:"owner"`
}

// Page is one page of a listing. NextOffset is 0 on the last page.
type Page[T any] struct {
	Items      []T
	NextOffset int
}

type pageResponse[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next"`
}

// trackEntry wraps a track in library listings. Playlists name the field "item"; saved and
// recently played tracks name it "track".
type trackEntry struct {
	Track Track `json:"track"`
	Item  Track `json:"item"`
}

func getPage[T any](ctx context.Context, c *Client, path string, params url.Values, limit, offset int) (Page[T], error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("limit", strconv.Itoa(limit))
	if offset > 0 {
		params.Set("offset", strconv.Itoa(offset))
	}
	var response pageResponse[T]
	if err := c.do(ctx, http.MethodGet, path, params, nil, &response); err != nil {
		return Page[T]{}, err
	}
	page := Page[T]{Items: response.Items}
	if response.Next != "" {
		page.NextOffset = offset + limit
	}
	return page, nil
}

func trackPage(page Page[trackEntry], err error) (Page[Track], error) {
	tracks := make([]Track, 0, len(page.Items))
	for _, entry := range page.Items {
		track := entry.Item
		if track.URI == "" {
			track = entry.Track
		}
		tracks = append(tracks, track)
	}
	return Page[Track]{Items: tracks, NextOffset: page.NextOffset}, err
}

func (c *Client) Track(ctx context.Context, id string) (*Track, error) {
	var track Track
	if err := c.do(ctx, http.MethodGet, "/tracks/"+url.PathEscape(id), nil, nil, &track); err != nil {
		return nil, err
	}
	return &track, nil
}

func (c *Client) SavedTracks(ctx context.Context, offset int) (Page[Track], error) {
	return trackPage(getPage[trackEntry](ctx, c, "/me/tracks", nil, libraryPageSize, offset))
}

// RecentTracks returns the latest plays. The endpoint pages by time, so only the first
// page is offered.
func (c *Client) RecentTracks(ctx context.Context) (Page[Track], error) {
	page, err := trackPage(getPage[trackEntry](ctx, c, "/me/player/recently-played", nil, libraryPageSize, 0))
	page.NextOffset = 0
	return page, err
}

func (c *Client) Playlists(ctx context.Context, offset int) (Page[Playlist], error) {
	return getPage[Playlist](ctx, c, "/me/playlists", nil, libraryPageSize, offset)
}

func (c *Client) PlaylistTracks(ctx context.Context, id string, offset int) (Page[Track], error) {
	return trackPage(getPage[trackEntry](ctx, c, fmt.Sprintf("/playlists/%s/items", url.PathEscape(id)), nil, playlistItemPageSize, offset))
}

func (c *Client) AlbumTracks(ctx context.Context, id string, offset int) (Page[Track], error) {
	return getPage[Track](ctx, c, fmt.Sprintf("/albums/%s/tracks", url.PathEscape(id)), nil, libraryPageSize, offset)
}

func (c *Client) ArtistAlbums(ctx context.Context, id string, offset int) (Page[Album], error) {
	return getPage[Album](ctx, c, fmt.Sprintf("/artists/%s/albums", url.PathEscape(id)), url.Values{"include_groups": {"album,single"}}, artistAlbumPageSize, offset)
}

func (c *Client) AddToQueue(ctx context.Context, deviceID, uri string) error {
	params := url.Values{"uri": {uri}}
	if deviceID != "" {
		params.Set("device_id", deviceID)
	}
	return c.do(ctx, http.MethodPost, "/me/player/queue", params, nil, nil)
}
