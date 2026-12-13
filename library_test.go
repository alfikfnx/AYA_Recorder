package main

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPlaybackRoundTrip(t *testing.T) {
	for _, bits := range []int{16, 24, 32} {
		w, e := newWAV(t.TempDir(), 48000, bits)
		if e != nil {
			t.Fatal(e)
		}
		if e = w.write([]float32{.25, -.5, .75, -.25}); e != nil {
			t.Fatal(e)
		}
		if e = w.close(); e != nil {
			t.Fatal(e)
		}
		r, e := openWAVReader(w.path)
		if e != nil {
			t.Fatal(e)
		}
		if r.format.Rate != 48000 || r.format.Bits != bits {
			t.Fatal(r.format)
		}
		s, e := r.read(1)
		if e != nil || len(s) != 2 || s[0] != .25 || s[1] != -.5 {
			t.Fatal(s, e)
		}
		s, e = r.read(3)
		if e != nil || len(s) != 2 || s[0] != .75 || s[1] != -.25 {
			t.Fatal(s, e)
		}
		_, e = r.read(1)
		if e != io.EOF {
			t.Fatal(e)
		}
		r.close()
	}
}
func TestRenameValidation(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.wav")
	for _, n := range []string{"", "..", "../x", "a/b", "a\\b", "CON", "LPT1.txt", "x:", "x.", "x.mp3"} {
		if _, e := renameTarget(p, n); e == nil {
			t.Errorf("accepted %q", n)
		}
	}
	for _, n := range []string{"Новая запись", "Take 2.wav"} {
		v, e := renameTarget(p, n)
		if e != nil || filepath.Dir(v) != filepath.Dir(p) || filepath.Ext(v) != ".wav" {
			t.Fatal(v, e)
		}
	}
}
func TestPlaybackTruncated(t *testing.T) {
	w, e := newWAV(t.TempDir(), 48000, 24)
	if e != nil {
		t.Fatal(e)
	}
	w.write([]float32{.25, -.5})
	w.close()
	os.Truncate(w.path, 93)
	if r, e := openWAVReader(w.path); e == nil {
		r.close()
		t.Fatal("accepted truncated WAV")
	}
}
func TestPlaybackRF64(t *testing.T) {
	w, e := newWAV(t.TempDir(), 48000, 32)
	if e != nil {
		t.Fatal(e)
	}
	w.write([]float32{.25, -.5})
	w.close()
	b, _ := os.ReadFile(w.path)
	copy(b, "RF64")
	binary.LittleEndian.PutUint32(b[4:], 0xffffffff)
	copy(b[12:], "ds64")
	binary.LittleEndian.PutUint64(b[20:], uint64(len(b)-8))
	binary.LittleEndian.PutUint64(b[28:], 8)
	binary.LittleEndian.PutUint32(b[88:], 0xffffffff)
	os.WriteFile(w.path, b, 0644)
	r, e := openWAVReader(w.path)
	if e != nil {
		t.Fatal(e)
	}
	defer r.close()
	s, e := r.read(1)
	if e != nil || s[0] != .25 {
		t.Fatal(s, e)
	}
}

func TestPCM16ClippingAndHeader(t *testing.T) {
	w, e := newWAV(t.TempDir(), 44100, 16)
	if e != nil {
		t.Fatal(e)
	}
	if e = w.write([]float32{2, -2}); e != nil {
		t.Fatal(e)
	}
	if e = w.close(); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(w.path)
	if e != nil {
		t.Fatal(e)
	}
	if binary.LittleEndian.Uint16(b[56:]) != 1 || binary.LittleEndian.Uint16(b[70:]) != 16 || binary.LittleEndian.Uint32(b[64:]) != 176400 || int16(binary.LittleEndian.Uint16(b[92:])) != 32767 || int16(binary.LittleEndian.Uint16(b[94:])) != -32768 {
		t.Fatal("wrong PCM16 encoding")
	}
}
