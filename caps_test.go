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
		t.Errorf("entrées : got %v, want %v", got, want)
	}
	if got, want := capabilityValues(sampleCaps, 0xE7), []uint32{0, 1, 2, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("USB : got %v, want %v", got, want)
	}
	if got := capabilityValues(sampleCaps, 0x10); got != nil {
		t.Errorf("une commande sans valeurs doit renvoyer nil, got %v", got)
	}
	if got := capabilityValues(sampleCaps, 0x99); got != nil {
		t.Errorf("une commande absente doit renvoyer nil, got %v", got)
	}
	if got := capabilityValues("", 0x60); got != nil {
		t.Errorf("chaîne vide : got %v", got)
	}
	// Des majuscules, des sous-groupes et des codes proches ne doivent pas tromper l'analyse.
	nested := "(VCP(60(0F 11(AA BB) 12) 61(01 02)))"
	if got, want := capabilityValues(nested, 0x60), []uint32{15, 17, 18}; !reflect.DeepEqual(got, want) {
		t.Errorf("sous-groupes : got %v, want %v", got, want)
	}
}

func TestCapabilitiesFromString(t *testing.T) {
	c, ok := capabilitiesFromString(sampleCaps)
	if !ok || !c.FromMonitor || len(c.Inputs) != 5 || len(c.USB) != 4 {
		t.Fatalf("capacités : %+v, %v", c, ok)
	}
	if c.Inputs[0].Value != 15 || c.Inputs[4].Value != 27 {
		t.Errorf("les entrées doivent être triées : %+v", c.Inputs)
	}
	if _, ok := capabilitiesFromString("(prot(monitor))"); ok {
		t.Error("une chaîne sans entrées ne doit pas être acceptée")
	}
	fb := fallbackCapabilities("x")
	if fb.FromMonitor || len(fb.Inputs) == 0 || len(fb.USB) == 0 {
		t.Errorf("repli : %+v", fb)
	}
}
