package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

type Params struct {
	Gain    float64
	EQ      [4]float64
	Balance float64
	Limiter bool
	Monitor bool
	Volume  float64
}

var frequencies = [4]float64{100, 400, 2000, 8500}

type Biquad struct {
	b0, b1, b2, a1, a2 float64
	z                  [2][2]float64
}

func (b *Biquad) configure(rate int, freq, gain float64) {
	if freq > float64(rate)*.45 {
		freq = float64(rate) * .45
	}
	a := math.Pow(10, gain/40)
	w := 2 * math.Pi * freq / float64(rate)
	alpha := math.Sin(w) / (2 * .85)
	c := math.Cos(w)
	a0 := 1 + alpha/a
	b.b0 = (1 + alpha*a) / a0
	b.b1 = -2 * c / a0
	b.b2 = (1 - alpha*a) / a0
	b.a1 = -2 * c / a0
	b.a2 = (1 - alpha/a) / a0
}
func (b *Biquad) sample(x float64, ch int) float64 {
	y := b.b0*x + b.z[ch][0]
	b.z[ch][0] = b.b1*x - b.a1*y + b.z[ch][1]
	b.z[ch][1] = b.b2*x - b.a2*y
	return y
}

type DSP struct {
	rate        int
	p           Params
	filters     [4]Biquad
	init        bool
	limiterGain float64
}

func (d *DSP) set(rate int, p Params) {
	if !d.init || rate != d.rate || p.EQ != d.p.EQ {
		for i := range d.filters {
			d.filters[i].configure(rate, frequencies[i], p.EQ[i])
		}
		if !d.init {
			d.limiterGain = 1
		}
		d.init = true
	}
	d.rate = rate
	d.p = p
}
func (d *DSP) process(data []float32) (in, out [2]float64) {
	in = d.preFX(data)
	out = d.postFX(data)
	return
}
func (d *DSP) preFX(data []float32) (in [2]float64) {
	g := math.Pow(10, d.p.Gain/20)
	bal := [2]float64{1, 1}
	if d.p.Balance > 0 {
		bal[0] = 1 - d.p.Balance
	} else {
		bal[1] = 1 + d.p.Balance
	}
	for i, x := range data {
		ch := i % 2
		v := float64(x)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		in[ch] = math.Max(in[ch], math.Abs(v))
		v *= g * bal[ch]
		for j := range d.filters {
			v = d.filters[j].sample(v, ch)
		}
		data[i] = float32(v)
	}
	return
}
func (d *DSP) postFX(data []float32) (out [2]float64) {
	if !d.p.Limiter {
		d.limiterGain = 1
	}
	release := math.Exp(-1 / (.080 * float64(d.rate)))
	for i := 0; i+1 < len(data); i += 2 {
		peak := math.Max(math.Abs(float64(data[i])), math.Abs(float64(data[i+1])))
		if d.p.Limiter {
			target := math.Min(1, .999/math.Max(peak, 1e-12))
			if target < d.limiterGain {
				d.limiterGain = target
			} else {
				d.limiterGain = math.Min(target, 1-(1-d.limiterGain)*release)
			}
		}
		for ch := 0; ch < 2; ch++ {
			v := float64(data[i+ch]) * d.limiterGain
			data[i+ch] = float32(v)
			out[ch] = math.Max(out[ch], math.Abs(v))
		}
	}
	return
}
func response(rate int, p Params, f float64) float64 {
	var result float64
	w := 2 * math.Pi * f / float64(rate)
	for i, fc := range frequencies {
		var b Biquad
		b.configure(rate, fc, p.EQ[i])
		nr := b.b0 + b.b1*math.Cos(w) + b.b2*math.Cos(2*w)
		ni := -b.b1*math.Sin(w) - b.b2*math.Sin(2*w)
		dr := 1 + b.a1*math.Cos(w) + b.a2*math.Cos(2*w)
		di := -b.a1*math.Sin(w) - b.a2*math.Sin(2*w)
		result += 10 * math.Log10((nr*nr+ni*ni)/(dr*dr+di*di))
	}
	return result
}

const fftN = 2048
const bands = 64

type Analyzer struct {
	ring  [2][fftN]float64
	pos   int
	count int
}

func (a *Analyzer) push(data []float32) {
	for i := 0; i+1 < len(data); i += 2 {
		l, r := float64(data[i]), float64(data[i+1])
		a.ring[0][a.pos] = l
		a.ring[1][a.pos] = r
		a.pos = (a.pos + 1) % fftN
		if a.count < fftN {
			a.count++
		}
	}
}
func (a *Analyzer) spectrum(rate int) (out [bands]float64) {
	l, r := a.channelSpectrum(rate, 0), a.channelSpectrum(rate, 1)
	for i := range out {
		out[i] = math.Max(l[i], r[i])
	}
	return
}
func (a *Analyzer) channelSpectrum(rate, ch int) (out [bands]float64) {
	var x [fftN]complex128
	for i := range x {
		w := .5 - .5*math.Cos(2*math.Pi*float64(i)/float64(fftN-1))
		x[i] = complex(a.ring[ch][(a.pos+i)%fftN]*w, 0)
	}
	for i, j := 1, 0; i < fftN; i++ {
		b := fftN >> 1
		for ; j&b != 0; b >>= 1 {
			j ^= b
		}
		j ^= b
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for n := 2; n <= fftN; n *= 2 {
		for k := 0; k < n/2; k++ {
			ang := -2 * math.Pi * float64(k) / float64(n)
			w := complex(math.Cos(ang), math.Sin(ang))
			for j := k; j < fftN; j += n {
				u, v := x[j], x[j+n/2]*w
				x[j], x[j+n/2] = u+v, u-v
			}
		}
	}
	for i := range out {
		lo := 20 * math.Pow(1000, float64(i)/bands)
		hi := 20 * math.Pow(1000, float64(i+1)/bands)
		start := int(math.Ceil(lo * fftN / float64(rate)))
		end := int(math.Ceil(hi * fftN / float64(rate)))
		if end <= start {
			end = start + 1
		}
		peak := 0.
		for j := start; j < end && j < fftN/2; j++ {
			v := math.Hypot(real(x[j]), imag(x[j])) * 4 / fftN
			if v > peak {
				peak = v
			}
		}
		out[i] = 20 * math.Log10(math.Max(peak, 1e-6))
	}
	return
}

type WAV struct {
	f          *os.File
	rate, bits int
	frames     int64
	path       string
	bytes      int64
}

func newWAV(folder string, rate, bits int) (*WAV, error) {
	if rate <= 0 || (bits != 16 && bits != 24 && bits != 32) {
		return nil, fmt.Errorf("invalid WAV format")
	}
	if err := os.MkdirAll(folder, 0755); err != nil {
		return nil, err
	}
	path := filepath.Join(folder, "AYA_"+time.Now().Format("20060102_150405.000")+".wav")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, err
	}
	w := &WAV{f: f, path: path, rate: rate, bits: bits}
	if err = w.header(); err != nil {
		f.Close()
		return nil, err
	}
	return w, nil
}
func (w *WAV) header() error {
	var h [92]byte
	copy(h[:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(w.bytes+84))
	copy(h[8:], "WAVEJUNK")
	binary.LittleEndian.PutUint32(h[16:], 28)
	copy(h[48:], "fmt ")
	binary.LittleEndian.PutUint32(h[52:], 16)
	format := uint16(1)
	if w.bits == 32 {
		format = 3
	}
	binary.LittleEndian.PutUint16(h[56:], format)
	binary.LittleEndian.PutUint16(h[58:], 2)
	binary.LittleEndian.PutUint32(h[60:], uint32(w.rate))
	binary.LittleEndian.PutUint32(h[64:], uint32(w.rate*2*w.bits/8))
	binary.LittleEndian.PutUint16(h[68:], uint16(2*w.bits/8))
	binary.LittleEndian.PutUint16(h[70:], uint16(w.bits))
	copy(h[72:], "fact")
	binary.LittleEndian.PutUint32(h[76:], 4)
	binary.LittleEndian.PutUint32(h[80:], uint32(min(w.frames, 0xffffffff)))
	copy(h[84:], "data")
	binary.LittleEndian.PutUint32(h[88:], uint32(w.bytes))
	if w.bytes+84 > 0xffffffff {
		copy(h[:], "RF64")
		binary.LittleEndian.PutUint32(h[4:], 0xffffffff)
		copy(h[12:], "ds64")
		binary.LittleEndian.PutUint64(h[20:], uint64(w.bytes+84))
		binary.LittleEndian.PutUint64(h[28:], uint64(w.bytes))
		binary.LittleEndian.PutUint64(h[36:], uint64(w.frames))
		binary.LittleEndian.PutUint32(h[88:], 0xffffffff)
	}
	_, err := w.f.WriteAt(h[:], 0)
	return err
}
func (w *WAV) write(samples []float32) error {
	if len(samples)%2 != 0 {
		return fmt.Errorf("non-stereo block")
	}
	b := make([]byte, len(samples)*w.bits/8)
	for i, v := range samples {
		if w.bits == 32 {
			binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
		} else if w.bits == 16 {
			x := int16(math.Round(math.Max(-1, math.Min(32767./32768, float64(v))) * 32768))
			binary.LittleEndian.PutUint16(b[i*2:], uint16(x))
		} else {
			x := int32(math.Round(math.Max(-1, math.Min(8388607./8388608, float64(v))) * 8388608))
			b[i*3] = byte(x)
			b[i*3+1] = byte(x >> 8)
			b[i*3+2] = byte(x >> 16)
		}
	}
	n, err := w.f.WriteAt(b, 92+w.bytes)
	w.bytes += int64(n)
	w.frames = w.bytes / int64(w.bits/4)
	if err == nil && n != len(b) {
		err = fmt.Errorf("short WAV write")
	}
	return err
}
func (w *WAV) close() error {
	err := w.header()
	e2 := w.f.Sync()
	e3 := w.f.Close()
	if err != nil {
		return err
	}
	if e2 != nil {
		return e2
	}
	return e3
}
