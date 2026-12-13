package main

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func TestFlat(t *testing.T) {
	var d DSP
	d.set(48000, Params{})
	s := []float32{.25, -.5, .1, -.2}
	in, out := d.process(s)
	if math.Abs(float64(s[0])-.25) > 1e-6 || in != out {
		t.Fatal(s, in, out)
	}
}
func TestGainLimiter(t *testing.T) {
	var d DSP
	d.set(48000, Params{Gain: 20, Limiter: true})
	s := []float32{.5, -.5}
	d.process(s)
	if math.Abs(float64(s[0])-.999) > 1e-6 {
		t.Fatal(s)
	}
}
func TestSpectrum(t *testing.T) {
	var a Analyzer
	s := make([]float32, fftN*2)
	for i := 0; i < fftN; i++ {
		s[i*2] = float32(math.Sin(2 * math.Pi * 1000 * float64(i) / 48000))
		s[i*2+1] = -s[i*2]
	}
	a.push(s)
	v := a.spectrum(48000)
	k := 0
	for i := range v {
		if v[i] > v[k] {
			k = i
		}
	}
	f := 20 * math.Pow(1000, float64(k)/bands)
	if f < 800 || f > 1100 {
		t.Fatal(f)
	}
}
func TestWAV(t *testing.T) {
	for _, bits := range []int{24, 32} {
		w, e := newWAV(t.TempDir(), 48000, bits)
		if e != nil {
			t.Fatal(e)
		}
		if e = w.write([]float32{.25, -.5}); e != nil {
			t.Fatal(e)
		}
		if e = w.close(); e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(w.path)
		if e != nil || string(b[:4]) != "RIFF" || binary.LittleEndian.Uint32(b[88:]) != uint32(bits/4) || len(b) != 92+bits/4 {
			t.Fatal(e, b)
		}
	}
}

func TestStereoDecode(t *testing.T) {
	b := []byte{0, 64, 0, 192}
	s := decode(b, Format{Rate: 48000, Channels: 2, Bits: 16, Block: 4}, 1, 0, false)
	if s[0] != .5 || s[1] != -.5 {
		t.Fatal(s)
	}
	s = decode(nil, Format{Channels: 2, Bits: 16, Block: 4}, 2, 0, true)
	if len(s) != 4 || s[0] != 0 || s[3] != 0 {
		t.Fatal(s)
	}
}
func TestEQResponse(t *testing.T) {
	p := Params{EQ: [4]float64{6, 0, 0, 0}}
	if math.Abs(response(48000, p, 100)-6) > 1e-6 {
		t.Fatal(response(48000, p, 100))
	}
}
func TestBalance(t *testing.T) {
	var d DSP
	d.set(48000, Params{Balance: 1})
	s := []float32{.5, .25}
	d.process(s)
	if math.Abs(float64(s[0])) > 1e-6 || math.Abs(float64(s[1])-.25) > 1e-6 {
		t.Fatal(s)
	}
}
func TestLongWAVHeader(t *testing.T) {
	w, e := newWAV(t.TempDir(), 48000, 32)
	if e != nil {
		t.Fatal(e)
	}
	w.bytes = 1 << 33
	w.frames = w.bytes / 8
	if e = w.close(); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(w.path)
	if e != nil || string(b[:4]) != "RF64" || binary.LittleEndian.Uint64(b[28:]) != 1<<33 {
		t.Fatal(e)
	}
}
