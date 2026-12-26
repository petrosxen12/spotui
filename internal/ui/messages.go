package ui

import (
	"time"

	"github.com/petrosxen12/spotui/internal/app"
)

type connectionMsg struct {
	user app.User
	err  error
}

type searchMsg struct {
	query   string
	results app.Results
	err     error
}

type playbackMsg struct {
	state app.PlaybackState
	err   error
}

type trackDetailsMsg struct {
	details app.TrackDetails
	err     error
}

type actionMsg struct {
	text string
	err  error
}

type devicesMsg struct {
	devices     []app.Device
	err         error
	pushHistory bool
}

type deviceCacheMsg struct {
	devices []app.Device
	err     error
}

type deviceSelectedMsg struct {
	device app.Device
	err    error
}

type helpMsg struct{}

type localPlayerStatusMsg struct {
	status localPlayerStatus
	err    error
}

type localPlayerActionMsg struct {
	text   string
	status localPlayerStatus
	action localPlayerAction
	err    error
}

type accentColorMsg struct {
	albumArtURL string
	color       string
	err         error
}

type pollTickMsg struct {
	at time.Time
}

type localPlayerPollTickMsg struct{}

type bootAnimationMsg struct{}
