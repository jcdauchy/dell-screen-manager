package main

import (
	"strings"
	"testing"
)

// edidFor builds a minimal 128-byte EDID with a manufacturer, a product code and a name descriptor.
func edidFor(m string, product uint16, name string) []byte {
	e := make([]byte, 128)
	v := uint16(m[0]-'A'+1)<<10 | uint16(m[1]-'A'+1)<<5 | uint16(m[2]-'A'+1)
	e[8], e[9] = byte(v>>8), byte(v)
	e[10], e[11] = byte(product), byte(product>>8)
	if name != "" {
		d := e[72:90] // second descriptor
		d[3] = 0xFC
		text := []byte(name + "\n")
		for i := 5; i < 18; i++ {
			d[i] = ' '
		}
		copy(d[5:18], text)
	}
	return e
}

func TestEdidIDAndName(t *testing.T) {
	e := edidFor("DEL", 0x429C, "DELL U4323QE")
	if got := edidID(e); got != "DEL429C" {
		t.Errorf("id: %q", got)
	}
	if got := edidName(e); got != "DELL U4323QE" {
		t.Errorf("name: %q", got)
	}
	if got := edidName(edidFor("LEN", 0x40A1, "")); got != "" {
		t.Errorf("no name descriptor must give an empty name, got %q", got)
	}
	if got := edidID(edidFor("LEN", 0x40A1, "")); got != "LEN40A1" {
		t.Errorf("id: %q", got)
	}
	// Truncated or empty data must not panic.
	for _, b := range [][]byte{nil, {1, 2, 3}, make([]byte, 60)} {
		if edidID(b) != "" && len(b) < 12 {
			t.Errorf("short EDID must give an empty id")
		}
		_ = edidName(b)
	}
	// A 13-character name fills the descriptor with no line feed.
	if got := edidName(edidFor("DEL", 1, "ABCDEFGHIJKLM")); !strings.HasPrefix(got, "ABCDEFGHIJKLM") {
		t.Errorf("long name: %q", got)
	}
}

func TestPickMonitor(t *testing.T) {
	laptop := MonitorInfo{Index: 0, ID: "LEN40A1", Name: "Generic PnP Monitor", DDC: false, Input: -1}
	dell := MonitorInfo{Index: 1, ID: "DEL429C", Name: "DELL U4323QE", DDC: true, Input: 17}
	other := MonitorInfo{Index: 2, ID: "ACR0001", Name: "Other", DDC: true, Input: 15}

	cases := []struct {
		name  string
		mons  []MonitorInfo
		id    string
		index int
		want  int
	}{
		{"laptop panel first, Dell second: pick the one that answers", []MonitorInfo{laptop, dell}, "", 0, 1},
		{"prefer Dell among several DDC monitors", []MonitorInfo{laptop, other, dell}, "", 0, 2},
		{"a configured ID wins even if the index moved", []MonitorInfo{dell, laptop}, "DEL429C", 1, 0},
		{"a configured ID is case-insensitive", []MonitorInfo{laptop, dell}, "del429c", 0, 1},
		{"unknown configured ID falls back to detection", []MonitorInfo{laptop, dell}, "XXX0000", 0, 1},
		{"old config with an explicit index is honoured", []MonitorInfo{laptop, dell, other}, "", 2, 2},
		{"index out of range falls back to detection", []MonitorInfo{laptop, dell}, "", 7, 1},
		{"nobody answers: index 0", []MonitorInfo{laptop, {Index: 1, ID: "AAA0001"}}, "", 0, 0},
		{"single monitor", []MonitorInfo{dell}, "", 0, 0},
		{"no monitor at all", nil, "", 0, 0},
	}
	for _, c := range cases {
		// In real data a monitor's Index is its position in the list: make the test data say so.
		mons := make([]MonitorInfo, len(c.mons))
		for i, m := range c.mons {
			m.Index = i
			mons[i] = m
		}
		if got := pickMonitor(mons, c.id, c.index); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
