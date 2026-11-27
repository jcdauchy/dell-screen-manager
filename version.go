package main

// Build information, set at build time (see the release workflow and install.ps1):
//
//	go build -ldflags "-X main.version=1.2.3 -X main.commit=abc1234 -X main.date=2026-11-27"
//
// A build without these flags reports the version "dev".
var (
	version = "dev"
	commit  = ""
	date    = ""
)

const appName = "Dell Screen Manager"

// shortVersion is what the UI shows: "v1.2.3", or "dev" for a local build.
func shortVersion() string {
	if version == "" || version == "dev" {
		return "dev"
	}
	return "v" + version
}

// versionString is the full description printed by the `version` command and written to the log:
// "1.2.3 (abc1234, 2026-11-27)", "dev (abc1234)" or just "dev".
func versionString() string {
	v := version
	if v == "" {
		v = "dev"
	}
	switch {
	case commit != "" && date != "":
		return v + " (" + commit + ", " + date + ")"
	case commit != "":
		return v + " (" + commit + ")"
	}
	return v
}

// appTitle is the program name followed by its version, e.g. the tray tooltip.
func appTitle() string { return appName + " " + shortVersion() }
