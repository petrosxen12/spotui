// Command spotui-demo runs the real TUI against an in-memory stand-in for Spotify, with an
// invented library. It is used to record the README demo without an account, and it never
// reads or writes the user's own spotui config.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/auth"
	"github.com/petrosxen12/spotui/internal/config"
	"github.com/petrosxen12/spotui/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "spotui-demo: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	dir, err := os.MkdirTemp("", "spotui-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.Setenv("XDG_CONFIG_HOME", dir); err != nil {
		return err
	}
	http.DefaultTransport = newFakeSpotify()

	token := &auth.Token{AccessToken: "demo", RefreshToken: "demo", ExpiresAt: time.Now().Add(time.Hour)}
	if err := auth.SaveToken(token); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.ClientID = "demo"
	service, err := app.NewPlayerService(cfg)
	if err != nil {
		return err
	}
	return ui.Run(service)
}
