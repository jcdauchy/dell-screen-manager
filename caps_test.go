package main

import (
	"reflect"
	"testing"
)

const sampleCaps = "(prot(monitor)type(lcd)model(U4323QE)cmds(01 02 03 07 0C E3 F3)" +
	"vcp(02 04 05 08 10 12 14(04 05 06 08 09 0B 0C) 16 18 1A 52 60(0F 11 12 13 1B) 62 8D(01 02) " +
	"AC AE B2 B6 C6 C8 C9 CC(02 03 04 06 09 0A 0D 0E) D6(01 04 05) DC(00) DF " +
	"E0 E1 E2(00 0C 0D 0F 10 11 13 14) E5 E7(00 01 02 03) E8 E9(00 01 02 21 22 24 2F 31) EE EF F1 F2 FD FE)" +
	"mccs_ver(2.2)asset_eep(40)mpu(01))"

func TestCapabilityValues(t *testing.T) {
	if got, want := capabilityValues(sampleCaps, 0x60), []uint32{15, 17, 18, 19, 27}; !reflect.DeepEqual(got, want) {
		t.Errorf("inputs: got %v, want %v", got, want)
	}
	if got, want := capabilityValues(sampleCaps, 0xE7), []uint32{0, 1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("USB: got %v, want %v", got, want)
	}
	if got := capabilityValues(sampleCaps, 0x10); got != nil {
		t.Errorf("a command without values must return nil, got %v", got)
	}
	if got := capabilityValues(sampleCaps, 0x99); got != nil {
		t.Errorf("an absent command must return nil, got %v", got)
	}
	if got := capabilityValues("", 0x60); got != nil {
		t.Errorf("empty string: got %v", got)
	}
	// Upper case, sub-groups and similar codes must not fool the parser.
	nested := "(VCP(60(0F 11(AA BB) 12) 61(01 02)))"
	if got, want := capabilityValues(nested, 0x60), []uint32{15, 17, 18}; !reflect.DeepEqual(got, want) {
		t.Errorf("sub-groups: got %v, want %v", got, want)
	}
}

func TestCapDataFromString(t *testing.T) {
	d, ok := capDataFromString(sampleCaps)
	if !ok || len(d.inputs) != 5 || len(d.usb) != 4 {
		t.Fatalf("capabilities: %+v, %v", d, ok)
	}
	if d.inputs[0] != 15 || d.inputs[4] != 27 {
		t.Errorf("inputs must be sorted: %v", d.inputs)
	}
	if _, ok := capDataFromString("(prot(monitor))"); ok {
		t.Error("a string without inputs must not be accepted")
	}
}

// The labels follow the current language; the values do not.
func TestCapabilityLabelsFollowLanguage(t *testing.T) {
	defer setLang(curLang())
	d, _ := capDataFromString(sampleCaps)

	setLang("en")
	en := buildCapabilities(d, true, "")
	setLang("fr")
	fr := buildCapabilities(d, true, "")

	if en.Inputs[1].Value != fr.Inputs[1].Value {
		t.Error("values must not depend on the language")
	}
	if en.Inputs[1].Label != "HDMI 1 (value 17)" || fr.Inputs[1].Label != "HDMI 1 (valeur 17)" {
		t.Errorf("labels: %q / %q", en.Inputs[1].Label, fr.Inputs[1].Label)
	}
	if en.Inputs[3].Label != "Input 19" || fr.Inputs[3].Label != "Entrée 19" {
		t.Errorf("unnamed input: %q / %q", en.Inputs[3].Label, fr.Inputs[3].Label)
	}
	fb := fallbackCapabilities("x")
	if fb.FromMonitor || len(fb.Inputs) == 0 || len(fb.USB) == 0 {
		t.Errorf("fallback: %+v", fb)
	}
}
