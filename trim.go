package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type Waveform struct {
	Format Format
	Frames int64
	Peaks  [][2]float32
}

// Only native recorder stereo formats; copying raw frames avoids requantization.
func trimFormat(f Format) bool {
	return f.Channels == 2 && (f.Bits == 16 && !f.Float || f.Bits == 24 && !f.Float || f.Bits == 32 && f.Float)
}
func (r *wavReader) limitRange(start, end int64) error {
	frames := r.remaining / int64(r.format.Block)
	if start < 0 || start >= end || end > frames {
		return fmt.Errorf("invalid selection")
	}
	if _, e := r.f.Seek(start*int64(r.format.Block), io.SeekCurrent); e != nil {
		return e
	}
	r.remaining = (end - start) * int64(r.format.Block)
	return nil
}
func loadWaveform(path string, bins int, cancel <-chan struct{}) (Waveform, error) {
	r, e := openWAVReader(path)
	if e != nil {
		return Waveform{}, e
	}
	defer r.close()
	if !trimFormat(r.format) {
		return Waveform{}, fmt.Errorf("Editor supports stereo WAV PCM16/24 and float32")
	}
	n := r.remaining / int64(r.format.Block)
	if n == 0 || bins < 1 {
		return Waveform{}, fmt.Errorf("empty recording")
	}
	bins = int(min(int64(bins), n))
	v := Waveform{r.format, n, make([][2]float32, bins)}
	var pos int64
	for r.remaining > 0 {
		select {
		case <-cancel:
			return Waveform{}, fmt.Errorf("cancelled")
		default:
		}
		samples, e := r.read(16384)
		if e != nil {
			return Waveform{}, e
		}
		for i := 0; i < len(samples); i += 2 {
			b := min(bins-1, int(float64(pos)*float64(bins)/float64(n)))
			for c := 0; c < 2; c++ {
				p := float32(math.Abs(float64(samples[i+c])))
				if !math.IsNaN(float64(p)) && p > v.Peaks[b][c] {
					v.Peaks[b][c] = min(p, 1)
				}
			}
			pos++
		}
	}
	return v, nil
}
func moveTrimMarker(start, end, total int64, left bool, target int64) (int64, int64) {
	if total < 1 {
		return 0, 0
	}
	if left {
		start = max(0, min(end-1, target))
	} else {
		end = max(start+1, min(total, target))
	}
	return start, end
}
func trimCopy(path string, start, end int64) (string, error) {
	r, e := openWAVReader(path)
	if e != nil {
		return "", e
	}
	defer r.close()
	if !trimFormat(r.format) {
		return "", fmt.Errorf("unsupported editor WAV format")
	}
	if e = r.limitRange(start, end); e != nil {
		return "", e
	}
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	dir := filepath.Dir(path)
	// Keep incomplete exports out of the recordings list; publish without replacing.
	tmp, e := os.CreateTemp(dir, ".aya-trim-*.partial")
	if e != nil {
		return "", e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := WAV{f: tmp, rate: r.format.Rate, bits: r.format.Bits, frames: end - start, bytes: r.remaining}
	if e = w.header(); e != nil {
		return "", e
	}
	if _, e = tmp.Seek(92, io.SeekStart); e != nil {
		return "", e
	}
	if _, e = io.CopyN(tmp, r.f, r.remaining); e != nil {
		return "", e
	}
	if e = tmp.Sync(); e != nil {
		return "", e
	}
	if e = tmp.Close(); e != nil {
		return "", e
	}
	for i := 1; i <= 10000; i++ {
		suffix := "_trim"
		if i > 1 {
			suffix = fmt.Sprintf("_trim_%d", i)
		}
		// Leave room for suffix even for the longest names on Windows.
		b := []rune(base)
		if len(b) > 100 {
			b = b[:100]
		}
		dest := filepath.Join(dir, string(b)+suffix+".wav")
		if e = publishTrim(tmp.Name(), dest); os.IsExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		return dest, nil
	}
	return "", fmt.Errorf("too many existing trimmed copies")
}
