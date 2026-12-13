package main

import (
	"math"
	"runtime"
	"testing"
	"unsafe"
)

// Executable on Windows; cross-building this test does not execute it.
func TestVST2NativeFixture(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if unsafe.Offsetof(vstEffect{}.ProcessReplacing) != 120 || unsafe.Sizeof(vstEffect{}) != 192 {
		t.Fatal("AEffect ABI layout")
	}
	v, err := openVST2("testdata/test_vst2.dll", 48000)
	if err != nil {
		t.Fatal(err)
	}
	defer v.close()
	x := make([]float32, 2050)
	for i := range x {
		x[i] = 0.5
	}
	v.process(x)
	for _, v := range x {
		if math.Abs(float64(v-.25)) > 1e-6 {
			t.Fatalf("bad audio %v", v)
		}
	}
	p, n := v.parameters(0)
	if n != 1 || len(p) != 1 || p[0].Name != "Gain" || p[0].Value != .5 {
		t.Fatal(p, n)
	}
	v.setParam(0, .8)
	x = []float32{.5, -.5}
	v.process(x)
	if math.Abs(float64(x[0]-.4)) > 1e-6 || math.Abs(float64(x[1]+.4)) > 1e-6 {
		t.Fatal(x)
	}
}
