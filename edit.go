package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Maximum 256 MiB of decoded stereo samples per working track. Long files
// retain the existing streaming trim editor instead of exhausting memory.
const maxEditFrames = 32 * 1024 * 1024

var errEditLarge = fmt.Errorf("Recording too long for full editor; streaming trim available")

func readEdit(path string, cancel <-chan struct{}) ([]float32, Format, error) {
	r, e := openWAVReader(path)
	if e != nil {
		return nil, Format{}, e
	}
	defer r.close()
	n := r.remaining / int64(r.format.Block)
	if n > maxEditFrames {
		return nil, r.format, errEditLarge
	}
	if n < 1 {
		return nil, r.format, fmt.Errorf("empty recording")
	}
	if r.format.Channels > 2 {
		return nil, r.format, fmt.Errorf("Editor supports mono or stereo WAV")
	}
	s := make([]float32, 0, int(n)*2)
	for r.remaining > 0 {
		select {
		case <-cancel:
			return nil, r.format, fmt.Errorf("cancelled")
		default:
		}
		b, e := r.read(16384)
		if e != nil {
			return nil, r.format, e
		}
		for i, v := range b {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				b[i] = 0
			}
		}
		s = append(s, b...)
	}
	return s, r.format, nil
}
func copyFrames(s []float32, a, b int64) []float32 {
	a = max(0, min(a, int64(len(s)/2)))
	b = max(a, min(b, int64(len(s)/2)))
	return append([]float32(nil), s[a*2:b*2]...)
}
func spliceFrames(s []float32, a, b int64, insert []float32) []float32 {
	a = max(0, min(a, int64(len(s)/2)))
	b = max(a, min(b, int64(len(s)/2)))
	o := make([]float32, 0, len(s)-int((b-a)*2)+len(insert))
	o = append(o, s[:a*2]...)
	o = append(o, insert...)
	return append(o, s[b*2:]...)
}

// Windows virtual keys for Backspace and Delete, shared with portable tests.
func isEditorDeleteKey(key uintptr) bool {
	return key == 0x08 || key == 0x2e
}

// Delete a nonempty frame-aligned range without touching the clipboard or source.
func deleteSelection(s []float32, a, b int64) ([]float32, bool) {
	if a < 0 || b <= a || b > int64(len(s)/2) {
		return s, false
	}
	return spliceFrames(s, a, b, nil), true
}
func mixFrames(s, clip []float32, at int64, gain float32) []float32 {
	at = max(0, min(at, int64(len(s)/2)))
	o := make([]float32, max(len(s), int(at)*2+len(clip)))
	copy(o, s)
	for i, v := range clip {
		o[int(at)*2+i] += v * gain
	}
	return o
}
func sampleAt(s []float32, p float64, c int) float32 {
	n := len(s) / 2
	if n == 0 {
		return 0
	}
	p = max(0, min(float64(n-1), p))
	i := int(p)
	f := float32(p - float64(i))
	return s[2*i+c]*(1-f) + s[2*min(i+1, n-1)+c]*f
}
func resampleFrames(s []float32, from, to int) ([]float32, error) {
	if from == to {
		return s, nil
	}
	n := int64(math.Round(float64(len(s)/2) * float64(to) / float64(from)))
	if n < 1 || n > maxEditFrames {
		return nil, errEditLarge
	}
	o := make([]float32, n*2)
	for i := int64(0); i < n; i++ {
		for c := 0; c < 2; c++ {
			o[2*i+int64(c)] = sampleAt(s, float64(i)*float64(from)/float64(to), c)
		}
	}
	return o, nil
}

// Duration-preserving, stereo-linked granular pitch shifter. Align grains by
// correlation in the overlap; not intended as a transparent mastering DSP.
func pitchFrames(s []float32, rate int, semi float64) []float32 {
	if semi == 0 || len(s) < 4 {
		return append([]float32(nil), s...)
	}
	n := len(s) / 2
	hop := max(16, rate/50)
	grain := hop * 2
	ratio := math.Pow(2, semi/12)
	o := make([]float32, len(s))
	window := make([]float32, grain)
	for j := range window {
		window[j] = float32(.5 - .5*math.Cos(2*math.Pi*float64(j)/float64(grain)))
	}
	for start := -hop; start < n; start += hop {
		base := float64(start+hop) - float64(hop)*ratio
		offset := 0
		if start >= 0 {
			best := -2.
			step := max(1, rate/8000)
			search := max(1, rate/160)
			for d := -search; d <= search; d += step {
				var dot, aa, bb float64
				for j := hop / 8; j < hop*7/8 && start+j < n; j += max(1, hop/64) {
					a := float64(o[2*(start+j)])
					b := float64(sampleAt(s, base+float64(d)+float64(j)*ratio, 0))
					dot += a * b
					aa += a * a
					bb += b * b
				}
				score := dot/math.Sqrt(aa*bb+1e-20) - .002*math.Abs(float64(d))/float64(search)
				if score > best {
					best = score
					offset = d
				}
			}
		}
		for j := 0; j < grain; j++ {
			i := start + j
			if i < 0 || i >= n {
				continue
			}
			p := base + float64(offset) + float64(j)*ratio
			for c := 0; c < 2; c++ {
				o[2*i+c] += sampleAt(s, p, c) * window[j]
			}
		}
	}
	return o
}
func estimateBPM(s []float32, rate int) float64 {
	hop := max(1, rate/100)
	n := min(len(s)/2, rate*90) / hop
	if n < 400 {
		return 0
	}
	env := make([]float64, n)
	prev := 0.
	for i := range env {
		var e float64
		for j := i * hop; j < (i+1)*hop; j++ {
			l, r := float64(s[2*j]), float64(s[2*j+1])
			e += l*l + r*r
		}
		e = math.Sqrt(e / float64(hop))
		env[i] = max(0, e-prev)
		prev = e
	}
	var sum float64
	for _, v := range env {
		sum += v * v
	}
	if sum < 1e-8 {
		return 0
	}
	best := 0.
	lagBest := 0
	for lag := 33; lag <= 100; lag++ {
		var a, b, c float64
		for i := lag; i < n; i++ {
			x, y := env[i], env[i-lag]
			a += x * y
			b += x * x
			c += y * y
		}
		score := a / math.Sqrt(b*c+1e-20)
		score *= 1 - .001*float64(lag-33)
		if score > best {
			best = score
			lagBest = lag
		}
	}
	if best < .15 || lagBest == 0 {
		return 0
	}
	return math.Round(60*float64(rate)/float64(hop*lagBest)*10) / 10
}
func editPeaks(s []float32, start, end int64, bins int) [][2]float32 {
	start = max(0, min(start, int64(len(s)/2)))
	end = max(start, min(end, int64(len(s)/2)))
	n := end - start
	if n <= 0 || bins <= 0 {
		return nil
	}
	bins = int(min(n, int64(bins)))
	p := make([][2]float32, bins)
	for i := 0; i < bins; i++ {
		a := start + int64(i)*n/int64(bins)
		b := start + int64(i+1)*n/int64(bins)
		for j := a; j < b; j++ {
			for c := 0; c < 2; c++ {
				v := float32(math.Abs(float64(s[2*j+int64(c)])))
				if v > p[i][c] {
					p[i][c] = v
				}
			}
		}
	}
	return p
}
func saveEdit(path string, s []float32, rate, bits int) (string, error) {
	if len(s) < 2 || len(s)%2 != 0 {
		return "", fmt.Errorf("empty or invalid edit")
	}
	dir := filepath.Dir(path)
	tmp, e := os.CreateTemp(dir, ".aya-edit-*.partial")
	if e != nil {
		return "", e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w := &WAV{f: tmp, rate: rate, bits: bits}
	if e = w.header(); e != nil {
		return "", e
	}
	for i := 0; i < len(s); i += 32768 {
		if e = w.write(s[i:min(len(s), i+32768)]); e != nil {
			return "", e
		}
	}
	if e = w.close(); e != nil {
		return "", e
	}
	base := []rune(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
	if len(base) > 100 {
		base = base[:100]
	}
	for i := 1; i <= 10000; i++ {
		suffix := "_edit"
		if i > 1 {
			suffix = fmt.Sprintf("_edit_%d", i)
		}
		dest := filepath.Join(dir, string(base)+suffix+".wav")
		if e = publishTrim(tmp.Name(), dest); os.IsExist(e) {
			continue
		}
		return dest, e
	}
	return "", fmt.Errorf("too many edited copies")
}

func peakEdit(s []float32) float32 {
	var p float32
	for _, v := range s {
		p = max(p, float32(math.Abs(float64(v))))
	}
	return p
}
