package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestEditClipboard(t *testing.T) {
	s := []float32{1, 2, 3, 4, 5, 6}
	c := copyFrames(s, 1, 2)
	out := spliceFrames(s, 1, 2, nil)
	if len(out) != 4 || out[2] != 5 {
		t.Fatal(out)
	}
	out = spliceFrames(out, 1, 1, c)
	for i, v := range s {
		if out[i] != v {
			t.Fatal(out)
		}
	}
}
func TestEditMix(t *testing.T) {
	out := mixFrames([]float32{.2, .3, .4, .5}, []float32{.4, .6, .8, 1}, 1, .5)
	if len(out) != 6 || math.Abs(float64(out[2]-.6)) > 1e-6 || out[4] != .4 {
		t.Fatal(out)
	}
}
func TestEditPitch(t *testing.T) {
	rate := 16000
	s := make([]float32, rate*2)
	for i := 0; i < rate; i++ {
		s[2*i] = float32(.5 * math.Sin(2*math.Pi*220*float64(i)/float64(rate)))
		s[2*i+1] = s[2*i]
	}
	o := pitchFrames(s, rate, 12)
	if len(o) != len(s) {
		t.Fatal(len(o))
	}
	var z int
	for i := rate / 4; i < rate*3/4; i++ {
		if o[2*i-2] < 0 && o[2*i] >= 0 {
			z++
		}
	}
	if z < 195 || z > 245 {
		t.Fatal(z)
	}
}
func TestEditBPM(t *testing.T) {
	rate := 8000
	s := make([]float32, rate*12*2)
	for i := 0; i < 24; i++ {
		for j := 0; j < 100; j++ {
			p := i*rate/2 + j
			s[p*2] = .8
			s[p*2+1] = .8
		}
	}
	if b := estimateBPM(s, rate); math.Abs(b-120) > 2 {
		t.Fatal(b)
	}
	if estimateBPM(make([]float32, rate*8), rate) != 0 {
		t.Fatal("silence")
	}
}
func TestEditExport(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "test.wav")
	s := []float32{.1, -.2, .3, -.4}
	for i := 0; i < 2; i++ {
		f, e := saveEdit(p, s, 48000, 32)
		if e != nil {
			t.Fatal(e)
		}
		v, _, e := readEdit(f, nil)
		if e != nil || len(v) != len(s) || v[3] != s[3] {
			t.Fatal(v, e)
		}
		if i == 1 && filepath.Base(f) != "test_edit_2.wav" {
			t.Fatal(f)
		}
	}
}

func TestEditResampleAndZoom(t *testing.T) {
	s := []float32{0, 0, 1, -1, 0, 0, 0, 0}
	o, e := resampleFrames(s, 8000, 16000)
	if e != nil || len(o) != 16 || o[2] != .5 || o[3] != -.5 {
		t.Fatal(o, e)
	}
	p := editPeaks(s, 1, 3, 2)
	if len(p) != 2 || p[0][0] != 1 || p[0][1] != 1 || p[1][0] != 0 {
		t.Fatal(p)
	}
}
func TestEditMixGainAndPeak(t *testing.T) {
	s := []float32{.75, -.75}
	o := mixFrames(s, s, 0, 1)
	if peakEdit(o) != 1.5 || s[0] != .75 {
		t.Fatal(o, s)
	}
}

func TestEditorDeleteKeys(t *testing.T) {
	for _, key := range []uintptr{0x08, 0x2e} {
		if !isEditorDeleteKey(key) {
			t.Fatalf("missing delete key: %#x", key)
		}
	}
	for _, key := range []uintptr{0x20, 'X', 'C', 0x25} {
		if isEditorDeleteKey(key) {
			t.Fatalf("unexpected delete key: %#x", key)
		}
	}
}

func TestDeleteSelection(t *testing.T) {
	s := []float32{1, 2, 3, 4, 5, 6}
	out, ok := deleteSelection(s, 1, 2)
	if !ok || len(out) != 4 || out[0] != 1 || out[1] != 2 || out[2] != 5 || out[3] != 6 {
		t.Fatal(out, ok)
	}
	if s[2] != 3 || s[3] != 4 {
		t.Fatal("source modified")
	}
	for _, r := range [][2]int64{{1, 1}, {2, 1}, {-1, 2}, {1, 4}} {
		if _, ok := deleteSelection(s, r[0], r[1]); ok {
			t.Fatal("invalid selection", r)
		}
	}
	all, ok := deleteSelection(s, 0, 3)
	if !ok || all == nil || len(all) != 0 {
		t.Fatal("delete all", all, ok)
	}
}

func TestEditPeaksEmptyAfterDelete(t *testing.T) {
	if p := editPeaks([]float32{}, 0, 1, 10); len(p) != 0 {
		t.Fatal(p)
	}
}
