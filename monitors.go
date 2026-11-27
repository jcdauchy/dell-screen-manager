package main

import "strings"

// MonitorInfo describes a monitor Windows can talk to. A laptop usually reports two: its own panel,
// which does not answer DDC/CI, and the external monitor.
type MonitorInfo struct {
	Index       int    `json:"index"`
	ID          string `json:"id"`          // manufacturer + product code, e.g. "DEL429C"
	Name        string `json:"name"`        // e.g. "DELL U4323QE" (from the EDID), or the Windows description
	Description string `json:"description"` // Windows description, often "Generic PnP Monitor"
	DDC         bool   `json:"ddc"`         // answers DDC/CI (the input select command could be read)
	Input       int    `json:"input"`       // current value of command 60 when DDC is true, else -1
}

// pickMonitor chooses the index of the monitor to drive.
//
//  1. If the configuration names a monitor by ID, that one (the index can change when a dock or a
//     second screen is plugged in, the ID does not).
//  2. Otherwise a non-zero configured index is honoured (configurations written by older versions).
//  3. Otherwise the first monitor that answers DDC/CI, preferring a Dell (ID starting with "DEL");
//     index 0 if none answers, so that the error message names a real monitor.
func pickMonitor(mons []MonitorInfo, wantID string, wantIndex int) int {
	if len(mons) == 0 {
		return 0
	}
	if wantID != "" {
		for _, m := range mons {
			if strings.EqualFold(m.ID, wantID) {
				return m.Index
			}
		}
	} else if wantIndex > 0 && wantIndex < len(mons) {
		return wantIndex
	}
	best := -1
	for _, m := range mons {
		if !m.DDC {
			continue
		}
		if strings.HasPrefix(strings.ToUpper(m.ID), "DEL") {
			return m.Index
		}
		if best < 0 {
			best = m.Index
		}
	}
	if best >= 0 {
		return best
	}
	return 0
}
