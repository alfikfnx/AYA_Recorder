package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

type Playback struct {
	mu           sync.Mutex
	path, status string
	cancel, done chan struct{}
	position     int64
}

func (p *Playback) snapshot() (string, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.path, p.status
}
func (p *Playback) positionSnapshot() int64 { p.mu.Lock(); defer p.mu.Unlock(); return p.position }
func (p *Playback) stop() {
	p.mu.Lock()
	cancel, done := p.cancel, p.done
	p.mu.Unlock()
	if cancel != nil {
		close(cancel)
		<-done
	}
	p.mu.Lock()
	p.cancel = nil
	p.done = nil
	p.path = ""
	p.position = 0
	p.status = ""
	p.mu.Unlock()
}
func (p *Playback) start(path, output string) {
	p.startRange(path, output, 0, 0)
}
func (p *Playback) startRange(path, output string, start, end int64) {
	p.stop()
	cancel, done := make(chan struct{}), make(chan struct{})
	p.mu.Lock()
	p.path = path
	p.position = start
	p.status = "Opening playback..."
	p.cancel = cancel
	p.done = done
	p.mu.Unlock()
	go func() {
		defer close(done)
		err := playWAV(path, output, start, end, cancel, func() { p.mu.Lock(); p.status = "Playing: " + filepath.Base(path); p.mu.Unlock() }, func(n int64) { p.mu.Lock(); p.position = start + n; p.mu.Unlock() })
		p.mu.Lock()
		p.path = ""
		p.status = "Playback finished"
		if err != nil {
			p.status = "Playback: " + err.Error()
		}
		p.mu.Unlock()
	}()
}
func (p *Playback) startSamples(path, output string, s []float32, rate int, start, end int64) {
	p.stop()
	cancel, done := make(chan struct{}), make(chan struct{})
	p.mu.Lock()
	p.path = path
	p.position = start
	p.status = "Opening playback..."
	p.cancel = cancel
	p.done = done
	p.mu.Unlock()
	go func() {
		defer close(done)
		pos := start
		err := renderStereo(output, rate, end-start, cancel, func(n int) ([]float32, error) { b := s[pos*2 : (pos+int64(n))*2]; pos += int64(n); return b, nil }, func() { p.mu.Lock(); p.status = "Playing: " + filepath.Base(path); p.mu.Unlock() }, func(n int64) { p.mu.Lock(); p.position = start + n; p.mu.Unlock() })
		p.mu.Lock()
		p.path = ""
		p.status = "Playback finished"
		if err != nil {
			p.status = "Playback: " + err.Error()
		}
		p.mu.Unlock()
	}()
}
func playWAV(path, output string, start, end int64, cancel <-chan struct{}, started func(), progress func(int64)) error {
	f, e := openWAVReader(path)
	if e != nil {
		return e
	}
	defer f.close()
	if end > 0 {
		if e = f.limitRange(start, end); e != nil {
			return e
		}
	}
	return renderStereo(output, f.format.Rate, f.remaining/int64(f.format.Block), cancel, f.read, started, progress)
}
func renderStereo(output string, rate int, remaining int64, cancel <-chan struct{}, read func(int) ([]float32, error), started func(), progress func(int64)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := coInit.Call(0, 0)
	if fail(hr) {
		return hrErr("Playback COM", hr)
	}
	defer coUninit.Call()
	if output == "" {
		en, e := enumerator()
		if e != nil {
			return e
		}
		var d, id uintptr
		hr := com(en, 4, 0, 1, uintptr(unsafe.Pointer(&d)))
		release(en)
		if fail(hr) {
			return hrErr("Default playback device", hr)
		}
		hr = com(d, 5, uintptr(unsafe.Pointer(&id)))
		release(d)
		if fail(hr) {
			return hrErr("Playback device ID", hr)
		}
		output = utf(id)
		coFree.Call(id)
	}
	r, e := openRender(output, rate)
	if e != nil {
		return e
	}
	defer r.close()
	started()
	var written int64
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-cancel:
			return nil
		case <-tick.C:
		}
		var padding uint32
		hr := com(r.client, 6, uintptr(unsafe.Pointer(&padding)))
		if fail(hr) {
			return hrErr("Playback padding", hr)
		}
		if padding > r.size {
			return fmt.Errorf("invalid playback buffer")
		}
		progress(max(0, written-int64(padding)))
		if remaining == 0 {
			if padding == 0 {
				return nil
			}
			continue
		}
		n := min(int(r.size-padding), int(remaining))
		if n == 0 {
			continue
		}
		data, e := read(n)
		if e != nil {
			return e
		}
		var dest uintptr
		hr = com(r.service, 3, uintptr(n), uintptr(unsafe.Pointer(&dest)))
		if fail(hr) {
			return hrErr("Playback buffer", hr)
		}
		out := unsafe.Slice((*float32)(unsafe.Pointer(dest)), n*2)
		for i, v := range data {
			if math.IsNaN(float64(v)) {
				v = 0
			}
			out[i] = max(-1, min(1, v))
		}
		hr = com(r.service, 4, uintptr(n), 0)
		written += int64(n)
		remaining -= int64(n)
		if fail(hr) {
			return hrErr("Playback release", hr)
		}
	}
}
