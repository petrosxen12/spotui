package auth

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/petrosxen12/spotui/internal/config"
	"github.com/petrosxen12/spotui/internal/spoterr"
)

func TestBuildAuthURLIncludesLibraryScopes(t *testing.T) {
	rawURL := buildAuthURL("client", "http://127.0.0.1/callback", "challenge", "state")
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse auth URL: %v", err)
	}

	gotScopes := make(map[string]bool)
	for _, scope := range strings.Fields(parsed.Query().Get("scope")) {
		gotScopes[scope] = true
	}
	for _, want := range []string{"user-library-read", "user-library-modify"} {
		if !gotScopes[want] {
			t.Fatalf("scope %q missing from %q", want, parsed.Query().Get("scope"))
		}
	}
}

func TestClassifyTokenErrorUsesErrorDescriptionAsAuthExpired(t *testing.T) {
	err := classifyTokenError(http.StatusBadRequest, nil, []byte(`{"error":"invalid_grant","error_description":"Failed to remove token"}`))

	if got := spoterr.KindOf(err); got != spoterr.KindAuthExpired {
		t.Fatalf("KindOf(err) = %q, want %q", got, spoterr.KindAuthExpired)
	}
	if got := err.Error(); got != "Spotify token error: Failed to remove token" {
		t.Fatalf("err.Error() = %q, want %q", got, "Spotify token error: Failed to remove token")
	}
}

func TestClassifyTokenErrorTreatsOutageAsRetryable(t *testing.T) {
	err := classifyTokenError(http.StatusBadGateway, nil, []byte("bad gateway from upstream"))

	if got := spoterr.KindOf(err); got != spoterr.KindNetworkFailure {
		t.Fatalf("KindOf(err) = %q, want %q", got, spoterr.KindNetworkFailure)
	}
	if got := err.Error(); got != "Spotify token error: bad gateway from upstream" {
		t.Fatalf("err.Error() = %q, want %q", got, "Spotify token error: bad gateway from upstream")
	}
}

func TestConcurrentRequestsShareOneTokenRefresh(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var mu sync.Mutex
	refreshes := 0
	stubTokenEndpoint(t, func(*http.Request) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		refreshes++
		if refreshes > 1 {
			return http.StatusBadRequest, `{"error":"invalid_grant"}`
		}
		return http.StatusOK, `{"access_token":"new","refresh_token":"rotated","expires_in":3600}`
	})
	if err := SaveToken(&Token{AccessToken: "old", RefreshToken: "first", ExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(&config.Config{ClientID: "client"})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if token, err := manager.ValidAccessToken(context.Background()); err != nil || token != "new" {
				t.Errorf("ValidAccessToken() = %q, %v", token, err)
			}
		}()
	}
	wg.Wait()
	if refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1", refreshes)
	}
}

func TestValidAccessTokenUsesTokenRefreshedByAnotherProcess(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stubTokenEndpoint(t, func(*http.Request) (int, string) {
		if err := SaveToken(&Token{AccessToken: "theirs", RefreshToken: "rotated", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Error(err)
		}
		return http.StatusBadRequest, `{"error":"invalid_grant"}`
	})
	if err := SaveToken(&Token{AccessToken: "old", RefreshToken: "first", ExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	manager, _ := NewManager(&config.Config{ClientID: "client"})

	if token, err := manager.ValidAccessToken(context.Background()); err != nil || token != "theirs" {
		t.Fatalf("ValidAccessToken() = %q, %v, want the other process's token", token, err)
	}
}

func stubTokenEndpoint(t *testing.T, respond func(*http.Request) (int, string)) {
	t.Helper()
	previous := tokenHTTPClient
	t.Cleanup(func() { tokenHTTPClient = previous })
	tokenHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		status, body := respond(r)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
