package spotify

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) Me(ctx context.Context) (*User, error) {
	var user User
	if err := c.do(ctx, http.MethodGet, "/me", nil, nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}

func (c *Client) Search(ctx context.Context, query string) (*SearchResults, error) {
	params := url.Values{
		"q":     {query},
		"type":  {"track,album,artist,playlist"},
		"limit": {"10"}, // the most Spotify allows
	}
	var response struct {
		Tracks    pageResponse[Track]    `json:"tracks"`
		Albums    pageResponse[Album]    `json:"albums"`
		Artists   pageResponse[Artist]   `json:"artists"`
		Playlists pageResponse[Playlist] `json:"playlists"`
	}
	if err := c.do(ctx, http.MethodGet, "/search", params, nil, &response); err != nil {
		return nil, err
	}
	return &SearchResults{
		Tracks:    response.Tracks.Items,
		Albums:    response.Albums.Items,
		Artists:   response.Artists.Items,
		Playlists: response.Playlists.Items,
	}, nil
}

func (c *Client) SaveTrack(ctx context.Context, trackID string) error {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("track ID is required")
	}
	return c.do(ctx, http.MethodPut, "/me/library", trackURIQuery(trackID), nil, nil)
}

func (c *Client) RemoveSavedTrack(ctx context.Context, trackID string) error {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return errors.New("track ID is required")
	}
	return c.do(ctx, http.MethodDelete, "/me/library", trackURIQuery(trackID), nil, nil)
}

func (c *Client) IsTrackSaved(ctx context.Context, trackID string) (bool, error) {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return false, errors.New("track ID is required")
	}

	var saved []bool
	if err := c.do(ctx, http.MethodGet, "/me/library/contains", trackURIQuery(trackID), nil, &saved); err != nil {
		return false, err
	}
	if len(saved) != 1 {
		return false, errors.New("Spotify returned an invalid saved-track response")
	}
	return saved[0], nil
}

func trackURIQuery(trackID string) url.Values {
	return url.Values{"uris": {"spotify:track:" + trackID}}
}
