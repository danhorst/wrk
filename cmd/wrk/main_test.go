package main

import (
	"runtime/debug"
	"strings"
	"testing"

	"github.com/danhorst/wrk"
)

func TestBuildVersion(t *testing.T) {
	base := strings.TrimSpace(assets.Version)
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef12345"}}}
	if got := buildVersion("", nil); got != base {
		t.Fatal(got)
	}
	if got := buildVersion("", info); got != base+"+dev.abcdef1" {
		t.Fatal(got)
	}
	info.Settings = append(info.Settings, debug.BuildSetting{Key: "vcs.modified", Value: "true"})
	if got := buildVersion("", info); got != base+"+dev.abcdef1.dirty" {
		t.Fatal(got)
	}
	if got := buildVersion("2.6.0", info); got != "2.6.0" {
		t.Fatal(got)
	}
}
