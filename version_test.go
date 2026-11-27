package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionStrings(t *testing.T) {
	oldV, oldC, oldD := version, commit, date
	defer func() { version, commit, date = oldV, oldC, oldD }()

	version, commit, date = "dev", "", ""
	if shortVersion() != "dev" || versionString() != "dev" {
		t.Errorf("local build: %q / %q", shortVersion(), versionString())
	}
	version, commit, date = "", "", ""
	if shortVersion() != "dev" || versionString() != "dev" {
		t.Errorf("empty version must read as dev: %q / %q", shortVersion(), versionString())
	}
	version, commit, date = "dev", "abc1234", ""
	if versionString() != "dev (abc1234)" {
		t.Errorf("dev with commit: %q", versionString())
	}
	version, commit, date = "1.2.3", "abc1234", "2026-11-27"
	if shortVersion() != "v1.2.3" {
		t.Errorf("short: %q", shortVersion())
	}
	if versionString() != "1.2.3 (abc1234, 2026-11-27)" {
		t.Errorf("full: %q", versionString())
	}
	if appTitle() != "Dell Screen Manager v1.2.3" {
		t.Errorf("title: %q", appTitle())
	}
}

// The release workflow injects the version with -X main.<name>: the names must match the variables
// of version.go, or a release would silently report "dev".
func TestReleaseWorkflowInjectsVersion(t *testing.T) {
	b, err := os.ReadFile(".github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	// A checkout on Windows may have CRLF line endings (git's autocrlf): compare on LF only.
	wf := strings.ReplaceAll(string(b), "\r\n", "\n")
	for _, name := range []string{"version", "commit", "date"} {
		if !strings.Contains(wf, "-X main."+name+"=") {
			t.Errorf("release.yml does not set main.%s with -X", name)
		}
	}
	// Only the top-level "on:" block is looked at (a job may legitimately be called "release").
	on := regexp.MustCompile(`(?ms)^on:\s*\n(.*?)^\S`).FindStringSubmatch(wf)
	if on == nil {
		t.Fatal("the on: block of release.yml was not found")
	}
	var triggers []string
	for _, line := range strings.Split(on[1], "\n") {
		if m := regexp.MustCompile(`^  ([a-z_]+):`).FindStringSubmatch(line); m != nil {
			triggers = append(triggers, m[1])
		}
	}
	if len(triggers) != 1 || triggers[0] != "workflow_dispatch" {
		t.Errorf("the release workflow must be triggered manually (workflow_dispatch) and only that way, got %v", triggers)
	}
	// Inputs must never be interpolated straight into a script (script injection): they go through env.
	for _, line := range strings.Split(wf, "\n") {
		trim := strings.TrimSpace(line)
		if strings.Contains(trim, "${{ inputs.") && !strings.HasPrefix(trim, "VERSION:") &&
			!strings.HasPrefix(trim, "DRAFT:") && !strings.HasPrefix(trim, "PRERELEASE:") {
			t.Errorf("an input is used outside the env block: %q", trim)
		}
	}
}
