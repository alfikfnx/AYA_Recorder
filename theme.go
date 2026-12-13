package main

import "math"

// Blend two Win32 COLORREF values; channels are stored R, G, B in low bytes.
func blendColor(a, b uintptr, t float64) uintptr {
	t = math.Max(0, math.Min(1, t))
	var out uintptr
	for shift := 0; shift < 24; shift += 8 {
		x, y := float64((a>>shift)&255), float64((b>>shift)&255)
		out |= uintptr(math.Round(x+(y-x)*t)) << shift
	}
	return out
}
func meterSegments(v float64, n int) int {
	if v <= 0 || math.IsNaN(v) || n <= 0 {
		return 0
	}
	f := math.Max(0, math.Min(1, (20*math.Log10(v)+60)/60))
	return int(math.Floor(f*float64(n) + 1e-9))
}
