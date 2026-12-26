package spotify

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func (c *Client) Pause(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPut, "/me/player/pause", deviceQuery(deviceID), nil, nil)
}

func (c *Client) Resume(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPut, "/me/player/play", deviceQuery(deviceID), map[string]any{}, nil)
}

func (c *Client) Next(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPost, "/me/player/next", deviceQuery(deviceID), nil, nil)
}

func (c *Client) Previous(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPost, "/me/player/previous", deviceQuery(deviceID), nil, nil)
}

// PlayTracks plays tracks in order, then stops.
func (c *Client) PlayTracks(ctx context.Context, deviceID string, uris []string) error {
	return c.do(ctx, http.MethodPut, "/me/player/play", deviceQuery(deviceID), map[string]any{"uris": uris}, nil)
}

// PlayContext plays an album, artist, or playlist, starting at trackURI when it is set.
func (c *Client) PlayContext(ctx context.Context, deviceID, contextURI, trackURI string) error {
	body := map[string]any{"context_uri": contextURI}
	if trackURI != "" {
		body["offset"] = map[string]string{"uri": trackURI}
	}
	return c.do(ctx, http.MethodPut, "/me/player/play", deviceQuery(deviceID), body, nil)
}

// Transfer moves playback to a device, keeping the current playing or paused state.
func (c *Client) Transfer(ctx context.Context, deviceID string) error {
	return c.do(ctx, http.MethodPut, "/me/player", nil, map[string]any{"device_ids": []string{deviceID}}, nil)
}

func (c *Client) SetVolume(ctx context.Context, percent int) error {
	return c.do(ctx, http.MethodPut, "/me/player/volume", url.Values{"volume_percent": {strconv.Itoa(percent)}}, nil, nil)
}

func (c *Client) Seek(ctx context.Context, position time.Duration) error {
	return c.do(ctx, http.MethodPut, "/me/player/seek", url.Values{"position_ms": {strconv.FormatInt(position.Milliseconds(), 10)}}, nil, nil)
}

func (c *Client) SetShuffle(ctx context.Context, enabled bool) error {
	return c.do(ctx, http.MethodPut, "/me/player/shuffle", url.Values{"state": {strconv.FormatBool(enabled)}}, nil, nil)
}

func (c *Client) SetRepeat(ctx context.Context, mode string) error {
	return c.do(ctx, http.MethodPut, "/me/player/repeat", url.Values{"state": {mode}}, nil, nil)
}

// deviceQuery targets a device, or whichever one is active when deviceID is empty.
func deviceQuery(deviceID string) url.Values {
	if deviceID == "" {
		return nil
	}
	return url.Values{"device_id": {deviceID}}
}
