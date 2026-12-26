package main

import "runtime/debug"

// version is set by GoReleaser.
var version = ""

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version // set by `go install ...@version`
	}
	return "dev"
}
