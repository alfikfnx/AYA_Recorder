package main

import "testing"

func TestThemeBlend(t *testing.T) {
	a, b := uintptr(0x000000), uintptr(0xffffff)
	if blendColor(a, b, 0) != a || blendColor(a, b, 1) != b || blendColor(a, b, .5) != 0x808080 {
		t.Fatal("invalid COLORREF interpolation")
	}
	if blendColor(a, b, -2) != a || blendColor(a, b, 3) != b {
		t.Fatal("blend must clamp")
	}
	if blendColor(0x0000ff, 0xff0000, .5) != 0x800080 {
		t.Fatal("channel bleed")
	}
}
func TestMeterSegments(t *testing.T) {
	if meterSegments(0, 40) != 0 || meterSegments(1, 40) != 40 || meterSegments(2, 40) != 40 {
		t.Fatal("meter boundaries")
	}
	if n := meterSegments(.1, 40); n != 26 {
		t.Fatalf("-20 dB: %d", n)
	}
}
