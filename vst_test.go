package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanVSTDoesNotLoadDLLs(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "not-a-plugin.dll"), []byte("not a PE"), 0600)
	os.WriteFile(filepath.Join(d, "Broken.vst3"), []byte("not a PE"), 0600)
	got := scanVST([]string{d, d})
	if len(got) != 1 || got[0].Kind != "VST3" || got[0].Loadable {
		t.Fatalf("%+v", got)
	}
}
func TestVSTFolderDedup(t *testing.T) {
	d := t.TempDir()
	got := addVSTFolder([]string{d}, filepath.Join(d, "."))
	if !reflect.DeepEqual(got, []string{d}) {
		t.Fatal(got)
	}
}
func TestFXChainOrderAndBypass(t *testing.T) {
	c := []fxSlot{{Processor: &testFX{2, 0}}, {Processor: &testFX{1, 1}}, {Processor: &testFX{100, 0}, Bypass: true}}
	x := []float32{1, 2, -1, -2}
	processFX(c, x)
	if !reflect.DeepEqual(x, []float32{3, 5, -1, -3}) {
		t.Fatal(x)
	}
}

type testFX struct{ gain, add float32 }

func (f *testFX) process(x []float32) {
	for i := range x {
		x[i] = x[i]*f.gain + f.add
	}
}
func (f *testFX) close()             {}
func (f *testFX) configure(rate int) {}

func TestScanValidVST2Export(t *testing.T) {
	if !hasVST2Export("testdata/test_vst2.dll") {
		t.Fatal("fixture export not found")
	}
	got := scanVST([]string{"testdata"})
	if len(got) != 1 || !got[0].Loadable || got[0].Kind != "VST2 x64" {
		t.Fatal(got)
	}
}
func TestFXBeforeLimiter(t *testing.T) {
	d := DSP{}
	d.set(48000, Params{Limiter: true})
	x := []float32{0.8, -0.5}
	in := d.preFX(x)
	processFX([]fxSlot{{Processor: &testFX{2, 0}}}, x)
	out := d.postFX(x)
	if in[0] < 0.79 || out[0] > 1 || x[0] < 0.99 || x[1] > -0.60 {
		t.Fatalf("in=%v out=%v x=%v", in, out, x)
	}
}
