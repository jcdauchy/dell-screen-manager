package main

import (
	"fmt"
	"strings"
)

// An EDID block is the 128-byte identity card every monitor sends to the computer. Windows keeps a copy
// in the registry. Two things are read from it: the product identifier and the monitor's name.

// edidID returns the manufacturer and product code, e.g. "DEL429C" for a Dell U4323QE. It is the same
// identifier Windows uses in a monitor's device ID (MONITOR\DEL429C\...).
func edidID(edid []byte) string {
	if len(edid) < 12 {
		return ""
	}
	m := uint16(edid[8])<<8 | uint16(edid[9]) // three letters, 5 bits each, A = 1
	letters := []byte{byte(m>>10&31) + 'A' - 1, byte(m>>5&31) + 'A' - 1, byte(m&31) + 'A' - 1}
	product := uint16(edid[11])<<8 | uint16(edid[10]) // little endian
	return fmt.Sprintf("%s%04X", letters, product)
}

// edidName returns the monitor name stored in the EDID (descriptor 0xFC, e.g. "DELL U4323QE"), or ""
// if there is none.
func edidName(edid []byte) string {
	if len(edid) < 128 {
		return ""
	}
	for off := 54; off+18 <= 126; off += 18 { // the four 18-byte descriptors
		d := edid[off : off+18]
		if d[0] == 0 && d[1] == 0 && d[2] == 0 && d[3] == 0xFC {
			text := d[5:18]
			if i := indexByte(text, 0x0A); i >= 0 { // the name ends with a line feed
				text = text[:i]
			}
			return strings.TrimSpace(string(text))
		}
	}
	return ""
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}
