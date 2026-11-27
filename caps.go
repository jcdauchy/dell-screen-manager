package main

import (
	"strconv"
	"strings"
)

// capabilityValues extracts from an MCCS capabilities string (the one the monitor returns on request)
// the allowed values of a VCP command. Example string:
//
//	(prot(monitor)type(lcd)vcp(10 12 60(0F 11 12 1B) E7(00 01))mccs_ver(2.2))
//
// capabilityValues(string, 0x60) returns 15, 17, 18, 27. It returns nil if the command is absent or
// has no list of values.
func capabilityValues(caps string, code byte) []uint32 {
	low := strings.ToLower(caps)
	start := strings.Index(low, "vcp(")
	if start < 0 {
		return nil
	}
	s := low[start+len("vcp("):]
	want := strconv.FormatUint(uint64(code)|0x100, 16)[1:] // two hexadecimal digits, e.g. "0f"
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ')':
			return nil // end of the vcp(...) section
		case c == ' ':
			i++
			continue
		}
		j := i
		for j < len(s) && isHex(s[j]) {
			j++
		}
		if j == i {
			i++ // unexpected character
			continue
		}
		tok := s[i:j]
		i = j
		for i < len(s) && s[i] == ' ' {
			i++
		}
		var vals []uint32
		if i < len(s) && s[i] == '(' {
			vals, i = readGroup(s, i)
		}
		if tok == want {
			return vals
		}
	}
	return nil
}

// readGroup reads a "( ... )" group starting at s[i] == '(' and returns its top-level values
// (sub-groups are ignored), and the index after the closing parenthesis.
func readGroup(s string, i int) ([]uint32, int) {
	depth := 0
	var vals []uint32
	for i < len(s) {
		switch s[i] {
		case '(':
			depth++
			i++
		case ')':
			depth--
			i++
			if depth == 0 {
				return vals, i
			}
		case ' ':
			i++
		default:
			j := i
			for j < len(s) && isHex(s[j]) {
				j++
			}
			if j == i {
				i++
				continue
			}
			if depth == 1 {
				if n, err := strconv.ParseUint(s[i:j], 16, 32); err == nil {
					vals = append(vals, uint32(n))
				}
			}
			i = j
		}
	}
	return vals, i
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
}
