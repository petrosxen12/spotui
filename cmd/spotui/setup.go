package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/mattn/go-isatty"
	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/auth"
	"github.com/petrosxen12/spotui/internal/config"
	"github.com/petrosxen12/spotui/internal/spoterr"
	"github.com/petrosxen12/spotui/internal/ui"
)

const loginTimeout = 5 * time.Minute

var clientIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func isInteractive() bool {
	return isatty.IsTerminal(os.Stdin.Fd()) && isatty.IsTerminal(os.Stdout.Fd())
}

func runTUI(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if isInteractive() {
		if err := ensureLogin(ctx, cfg, os.Stdin, os.Stdout); err != nil {
			return err
		}
	}
	service, err := app.NewPlayerService(cfg)
	if err != nil {
		return err
	}
	return ui.Run(service)
}

// ensureLogin walks the user through setup when there is no usable login. Problems that
// are not about the login itself, such as being offline, are left for the TUI to report.
func ensureLogin(ctx context.Context, cfg *config.Config, in io.Reader, out io.Writer) error {
	manager, err := auth.NewManager(cfg)
	if err != nil {
		return err
	}
	_, err = manager.ValidAccessToken(ctx)
	if err == nil {
		token, err := auth.LoadToken()
		if err != nil || len(token.MissingScopes()) == 0 {
			return nil
		}
		fmt.Fprint(out, "This version of spotui needs a few more Spotify permissions for its new features.\nLog in again now? [Y/n] ")
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(answer)), "n") {
			return nil
		}
		return login(ctx, cfg)
	}
	if cfg.ClientID != "" && spoterr.KindOf(err) != spoterr.KindAuthExpired {
		return nil
	}

	if cfg.ClientID == "" {
		if cfg.ClientID, err = promptClientID(in, out, cfg.RedirectURI); err != nil {
			return err
		}
	} else {
		fmt.Fprintln(out, "You need to log in to Spotify.")
	}
	return login(ctx, cfg)
}

func promptClientID(in io.Reader, out io.Writer, redirectURI string) (string, error) {
	fmt.Fprintf(out, `Welcome to spotui. Setup takes about two minutes and is only needed once.

Spotify asks each person to register their own app (the owner needs Premium):

  1. Open https://developer.spotify.com/dashboard and choose "Create app".
  2. Add this redirect URI:  %s
  3. Select "Web API", save, and copy the Client ID.

`, redirectURI)
	reader := bufio.NewReader(in)
	for {
		fmt.Fprint(out, "Client ID: ")
		line, err := reader.ReadString('\n')
		clientID := strings.ToLower(strings.TrimSpace(line))
		if clientIDPattern.MatchString(clientID) {
			return clientID, nil
		}
		if err != nil {
			return "", errors.New("setup canceled: no client ID entered")
		}
		fmt.Fprintln(out, "That does not look like a client ID. It is 32 letters and digits, and is not the client secret.")
	}
}

func login(ctx context.Context, cfg *config.Config) error {
	manager, err := auth.NewManager(cfg)
	if err != nil {
		return err
	}
	if err := config.Save(cfg); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	if _, err := manager.Login(ctx); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("login timed out after %s; run `spotui login` to try again", loginTimeout)
		}
		return err
	}
	fmt.Println("Logged in to Spotify.")
	return nil
}
