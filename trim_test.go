package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestTrimExactSamplesAndFormat(t *testing.T) {
	for _, bits := range []int{16, 24, 32} {
		w, e := newWAV(t.TempDir(), 48000, bits)
		if e != nil {
			t.Fatal(e)
		}
		if e = w.write([]float32{.125, -.125, .25, -.25, .875, -.875, .5, -.5}); e != nil {
			t.Fatal(e)
		}
		if e = w.close(); e != nil {
			t.Fatal(e)
		}
		original, _ := os.ReadFile(w.path)
		dest, e := trimCopy(w.path, 1, 3)
		if e != nil {
			t.Fatal(e)
		}
		if dest == w.path || filepath.Dir(dest) != filepath.Dir(w.path) {
			t.Fatal(dest)
		}
		r, e := openWAVReader(dest)
		if e != nil {
			t.Fatal(e)
		}
		if r.format.Bits != bits || r.format.Rate != 48000 || r.remaining != int64(4*bits/8) {
			t.Fatal(r.format, r.remaining)
		}
		data, _ := io.ReadAll(r.f)
		r.close()
		if !bytes.Equal(data, original[92+2*bits/8:92+6*bits/8]) {
			t.Fatal("sample bytes changed")
		}
		after, _ := os.ReadFile(w.path)
		if !bytes.Equal(after, original) {
			t.Fatal("source changed")
		}
		next, e := trimCopy(w.path, 1, 3)
		if e != nil || next == dest {
			t.Fatal(next, e)
		}
		for _, p := range [][2]int64{{-1, 2}, {2, 2}, {2, 5}, {3, 1}} {
			if _, e = trimCopy(w.path, p[0], p[1]); e == nil {
				t.Fatal("accepted invalid range", p)
			}
		}
	}
}
func TestWaveformStereoAndRange(t *testing.T) {
	w, e := newWAV(t.TempDir(), 48000, 32)
	if e != nil {
		t.Fatal(e)
	}
	w.write([]float32{.1, -.2, .9, -.4, -.7, .3, .2, .8})
	w.close()
	v, e := loadWaveform(w.path, 2, nil)
	if e != nil {
		t.Fatal(e)
	}
	if v.Frames != 4 || len(v.Peaks) != 2 || v.Peaks[0] != ([2]float32{.9, .4}) || v.Peaks[1] != ([2]float32{.7, .8}) {
		t.Fatal(v)
	}
	r, e := openWAVReader(w.path)
	if e != nil {
		t.Fatal(e)
	}
	defer r.close()
	if e = r.limitRange(1, 3); e != nil {
		t.Fatal(e)
	}
	s, e := r.read(10)
	if e != nil || len(s) != 4 || s[0] != .9 || s[3] != .3 {
		t.Fatal(s, e)
	}
	if _, e = r.read(1); e != io.EOF {
		t.Fatal(e)
	}
}
func TestTrimMarkerBounds(t *testing.T) {
	a, b := moveTrimMarker(2, 8, 10, true, 9)
	if a != 7 || b != 8 {
		t.Fatal(a, b)
	}
	a, b = moveTrimMarker(a, b, 10, false, -1)
	if a != 7 || b != 8 {
		t.Fatal(a, b)
	}
	a, b = moveTrimMarker(a, b, 10, false, 99)
	if b != 10 {
		t.Fatal(a, b)
	}
}

func TestTrimFloatUnclippedAndCancelled(t *testing.T) {
	w, e := newWAV(t.TempDir(), 96000, 32)
	if e != nil {
		t.Fatal(e)
	}
	if e = w.write([]float32{2.25, -3.5, .1, -.2}); e != nil {
		t.Fatal(e)
	}
	if e = w.close(); e != nil {
		t.Fatal(e)
	}
	p, e := trimCopy(w.path, 0, 1)
	if e != nil {
		t.Fatal(e)
	}
	r, e := openWAVReader(p)
	if e != nil {
		t.Fatal(e)
	}
	defer r.close()
	s, e := r.read(1)
	if e != nil || s[0] != 2.25 || s[1] != -3.5 || r.format.Rate != 96000 {
		t.Fatal(s, e)
	}
	stop := make(chan struct{})
	close(stop)
	if _, e = loadWaveform(w.path, 4, stop); e == nil {
		t.Fatal("ignored cancellation")
	}
}
