package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/petrosxen12/spotui/internal/config"
	"github.com/petrosxen12/spotui/internal/safetext"
	"github.com/petrosxen12/spotui/internal/spoterr"
)

const baseURL = "https://api.spotify.com/v1"

type tokenSource interface {
	ValidAccessToken(ctx context.Context) (string, error)
}

type Client struct {
	httpClient  *http.Client
	config      *config.Config
	tokenSource tokenSource
}

func NewClient(cfg *config.Config, source tokenSource) *Client {
	return &Client{
		httpClient:  &http.Client{Timeout: 15 * time.Second},
		config:      cfg,
		tokenSource: source,
	}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		bodyReader = bytes.NewReader(payload)
	}

	requestURL := baseURL + path
	if len(query) > 0 {
		requestURL += "?" + query.Encode()
	}

	token, err := c.tokenSource.ValidAccessToken(ctx)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, method, requestURL, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if isNetworkError(err) {
			return spoterr.Wrap(spoterr.KindNetworkFailure, "request Spotify API failed due to a network error", err)
		}
		return fmt.Errorf("request Spotify API: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return fmt.Errorf("read Spotify response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return classifyError(path, resp.StatusCode, resp.Header, respBody)
	}
	if out == nil || len(strings.TrimSpace(string(respBody))) == 0 {
		return nil
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decode Spotify response: %w", err)
	}
	safetext.CleanStrings(out)
	return nil
}

func classifyError(path string, status int, header http.Header, body []byte) error {
	var payload struct {
		Error struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &payload)

	message := payload.Error.Message
	if message == "" {
		message = strings.TrimSpace(string(body))
	}
	message = safetext.Clean(message)

	switch status {
	case http.StatusUnauthorized:
		return spoterr.New(spoterr.KindAuthExpired, "Spotify authentication failed or token refresh did not succeed; run `spotui login` again")
	case http.StatusForbidden:
		if strings.Contains(strings.ToLower(message), "premium") {
			return spoterr.New(spoterr.KindPremiumRequired, "Spotify Premium is required for playback control")
		}
		if strings.Contains(strings.ToLower(message), "scope") {
			return spoterr.New(spoterr.KindForbidden, "spotui needs more Spotify permissions for this; run `spotui login` again")
		}
		if strings.Contains(strings.ToLower(message), "restriction violated") {
			return spoterr.New(spoterr.KindRestricted, "the player refused that; it may not be possible right now, such as going back when there is no previous track")
		}
		return spoterr.New(spoterr.KindForbidden, fmt.Sprintf("Spotify denied the request: %s", message))
	case http.StatusNotFound:
		if !strings.HasPrefix(path, "/me/player") {
			return spoterr.New(spoterr.KindNotFound, "Spotify could not find that item")
		}
		return spoterr.New(spoterr.KindNoActiveDevice, "no active playback device found; start Spotify on a device or select one with `spotui use`")
	case http.StatusTooManyRequests:
		err := spoterr.New(spoterr.KindRateLimited, "Spotify rate limited the request")
		if retryAfter := parseRetryAfter(header.Get("Retry-After")); retryAfter > 0 {
			return spoterr.WithRetryAfter(err, retryAfter)
		}
		return err
	default:
		if message == "" {
			return fmt.Errorf("Spotify API returned HTTP %d", status)
		}
		return fmt.Errorf("Spotify API returned HTTP %d: %s", status, message)
	}
}

func parseRetryAfter(raw string) time.Duration {
	if raw == "" {
		return 0
	}
	seconds, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func isNetworkError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr)
}
