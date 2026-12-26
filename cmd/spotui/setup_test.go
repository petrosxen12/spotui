package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/petrosxen12/spotui/internal/auth"
	"github.com/petrosxen12/spotui/internal/config"
)

const testClientID = "0123456789abcdef0123456789abcdef"

func TestPromptClientIDRetriesUntilValid(t *testing.T) {
	var out bytes.Buffer
	got, err := promptClientID(strings.NewReader("nope\n  "+strings.ToUpper(testClientID)+" \n"), &out, config.DefaultRedirectURI)
	if err != nil || got != testClientID {
		t.Fatalf("promptClientID() = %q, %v", got, err)
	}
	for _, want := range []string{config.DefaultRedirectURI, "does not look like a client ID"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output is missing %q", want)
		}
	}
}

func TestPromptClientIDStopsAtEndOfInput(t *testing.T) {
	if _, err := promptClientID(strings.NewReader(""), &bytes.Buffer{}, ""); err == nil {
		t.Fatal("expected an error when input ends")
	}
}

func TestEnsureLoginIsSilentWithValidLogin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := auth.SaveToken(&auth.Token{AccessToken: "a", RefreshToken: "r", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ensureLogin(context.Background(), &config.Config{ClientID: testClientID}, strings.NewReader(""), &out); err != nil || out.Len() != 0 {
		t.Fatalf("ensureLogin() = %v, output %q; want silence", err, out.String())
	}
}

func TestEnsureLoginLetsUserDeclineNewPermissions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := auth.SaveToken(&auth.Token{AccessToken: "a", RefreshToken: "r", Scope: "user-library-read", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ensureLogin(context.Background(), &config.Config{ClientID: testClientID}, strings.NewReader("n\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "more Spotify permissions") {
		t.Fatalf("output = %q, want an explanation", out.String())
	}
}
