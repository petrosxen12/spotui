package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/petrosxen12/spotui/internal/app"
	"github.com/petrosxen12/spotui/internal/config"
	"github.com/spf13/cobra"
)

func newPlaybackCmds() []*cobra.Command {
	return []*cobra.Command{
		serviceCmd("status", "Show what is playing", cobra.NoArgs, runStatus),
		serviceCmd("queue <spotify-track-id|link|uri|last-search-track-index>", "Add a track to the queue", cobra.ExactArgs(1),
			func(ctx context.Context, service app.PlayerService, args []string) error {
				return service.AddToQueue(ctx, args[0])
			}),
		serviceCmd("volume <0-100>", "Set the volume of the active device", cobra.ExactArgs(1),
			func(ctx context.Context, service app.PlayerService, args []string) error {
				percent, err := strconv.Atoi(strings.TrimSuffix(args[0], "%"))
				if err != nil {
					return errors.New("volume must be between 0 and 100")
				}
				return service.SetVolume(ctx, percent)
			}),
		serviceCmd("seek <m:ss|seconds>", "Jump to a position in the current track", cobra.ExactArgs(1),
			func(ctx context.Context, service app.PlayerService, args []string) error {
				position, err := app.ParsePosition(args[0])
				if err != nil {
					return err
				}
				return service.Seek(ctx, position)
			}),
		serviceCmd("shuffle <on|off>", "Turn shuffle on or off", cobra.ExactArgs(1),
			func(ctx context.Context, service app.PlayerService, args []string) error {
				if args[0] != "on" && args[0] != "off" {
					return errors.New("shuffle must be on or off")
				}
				return service.SetShuffle(ctx, args[0] == "on")
			}),
		serviceCmd("repeat <off|context|track>", "Set the repeat mode", cobra.ExactArgs(1),
			func(ctx context.Context, service app.PlayerService, args []string) error {
				mode, err := app.ParseRepeatMode(args[0])
				if err != nil {
					return err
				}
				return service.SetRepeat(ctx, mode)
			}),
	}
}

func serviceCmd(use, short string, args cobra.PositionalArgs, run func(context.Context, app.PlayerService, []string) error) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  args,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			return withService(cfg, func(service app.PlayerService) error { return run(cmd.Context(), service, args) })
		},
	}
}

func runStatus(ctx context.Context, service app.PlayerService, _ []string) error {
	state, err := service.GetPlaybackState(ctx)
	if err != nil {
		return err
	}
	if state.ItemName == "" {
		fmt.Println("Nothing playing.")
		return nil
	}
	status := "Paused"
	if state.IsPlaying {
		status = "Playing"
	}
	fmt.Printf("%s:\t%s\n", status, state.ItemName)
	if state.ArtistName != "" {
		fmt.Printf("Artist:\t%s\n", state.ArtistName)
	}
	fmt.Printf("Position:\t%s / %s\n", state.Progress.Truncate(time.Second), state.Duration.Truncate(time.Second))
	fmt.Printf("Device:\t%s\n", state.Device.Name)
	if state.HasVolume {
		fmt.Printf("Volume:\t%d%%\n", state.Volume)
	}
	return nil
}
