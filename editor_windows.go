package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"unsafe"
)

type waveResult struct {
	wave    Waveform
	samples []float32
	bpm     float64
	err     error
}
type trimResult struct {
	path string
	err  error
}
type TrimEditor struct {
	path            string
	wave            Waveform
	start, end      int64
	loading, saving bool
	left            bool
	cancel          chan struct{}
	loaded          chan waveResult
	saved           chan trimResult
	notice          string
	advanced        *AdvancedEditor
	saveRange       bool
}

const waveX, waveW, waveY, waveH = 68, 1144, 172, 332

func (a *App) openEditor(path string) {
	a.playback.stop()
	e := &TrimEditor{path: path, loading: true, left: true, cancel: make(chan struct{}), loaded: make(chan waveResult, 1), saved: make(chan trimResult, 1)}
	a.editor = e
	go func() {
		samples, f, err := readEdit(path, e.cancel)
		if err == nil {
			w := Waveform{f, int64(len(samples) / 2), editPeaks(samples, 0, int64(len(samples)/2), waveW)}
			e.loaded <- waveResult{wave: w, samples: samples, bpm: estimateBPM(samples, f.Rate)}
			return
		}
		if err == errEditLarge {
			w, er := loadWaveform(path, waveW, e.cancel)
			e.loaded <- waveResult{wave: w, err: er}
			return
		}
		e.loaded <- waveResult{err: err}
	}()
}
func (a *App) closeEditor() {
	if a.editor == nil || a.editor.saving {
		return
	}
	close(a.editor.cancel)
	a.playback.stop()
	a.editor = nil
}
func (a *App) editorTick() {
	e := a.editor
	if e == nil {
		return
	}
	select {
	case r := <-e.loaded:
		e.loading = false
		if r.err != nil {
			e.notice = r.err.Error()
		} else {
			e.wave = r.wave
			e.start = 0
			e.end = r.wave.Frames
			e.notice = "Drag START / END markers. Only the highlighted range will be saved."
			if r.samples != nil {
				e.advanced = &AdvancedEditor{samples: r.samples, bpm: r.bpm, span: r.wave.Frames, grid: 1, mixGain: -6, peak: peakEdit(r.samples), done: make(chan advancedResult, 1)}
				e.notice = "Drag markers or select a range. Click ruler to seek."
			} else {
				e.notice = "Large file: streaming trim mode"
			}
		}
	default:
	}
	if e.advanced != nil {
		a.advancedTick(e)
	}
	select {
	case r := <-e.saved:
		e.saving = false
		if r.err != nil {
			e.notice = r.err.Error()
		} else {
			a.scan()
			a.selectPath(r.path)
			a.historyStart = min(max(0, a.selected), max(0, len(a.history)-7))
			e.notice = a.tr("Saved: ") + filepath.Base(r.path) + a.tr("  •  Original unchanged")
			if e.advanced != nil {
				if !e.saveRange {
					e.advanced.dirty = false
				}
			}
		}
	default:
	}
}
func trimTime(frames int64, rate int) string {
	if rate <= 0 {
		return "00:00:00.000"
	}
	ms := int64(math.Round(float64(frames) * 1000 / float64(rate)))
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}
func (e *TrimEditor) xAt(frame int64) int {
	if e.wave.Frames <= 0 {
		return waveX
	}
	return waveX + int(math.Round(float64(frame)/float64(e.wave.Frames)*waveW))
}
func (a *App) paintEditor(dc uintptr) {
	if a.editor.advanced != nil {
		a.paintAdvanced(dc)
		return
	}
	e := a.editor
	a.hits = nil
	gradient(dc, 0, 0, W, H, rgb(17, 22, 34), bg)
	gradient(dc, 0, 0, W, 60, rgb(31, 40, 58), rgb(12, 17, 26))
	a.text(dc, 22, 5, 700, 48, a.tr("AYA Recorder  /  WAVE EDITOR"), white, 26, true, 0)
	a.button(dc, 1090, 12, 168, 34, "← Record studio", "trimBack", 0, false, blue)
	a.box(dc, 12, 72, 1256, 485, "01  •  TRIM RECORDING")
	a.text(dc, 28, 111, 1200, 29, filepath.Base(e.path), white, 20, true, 0)
	desc := a.tr("Loading waveform…")
	if !e.loading {
		desc = fmt.Sprintf("STEREO  /  %d Hz  /  %d BIT  /  %s", e.wave.Format.Rate, e.wave.Format.Bits, trimTime(e.wave.Frames, e.wave.Format.Rate))
	}
	if e.wave.Frames == 0 && !e.loading {
		desc = a.tr("Waveform unavailable")
	}
	a.text(dc, 28, 140, 1200, 23, desc, muted, 13, true, 0)
	surface(dc, waveX-2, waveY-2, waveW+4, waveH+4, 6, rgb(12, 21, 35), black, edge)
	if e.wave.Frames > 0 {
		x1, x2 := e.xAt(e.start), e.xAt(e.end)
		fill(dc, x1, waveY, max(1, x2-x1), waveH, rgb(15, 48, 62))
		for i := 0; i <= 10; i++ {
			x := waveX + i*waveW/10
			line(dc, x, waveY, x, waveY+waveH, grid, 1)
			a.text(dc, max(waveX-32, x-45), waveY+waveH+8, 90, 20, trimTime(e.wave.Frames*int64(i)/10, e.wave.Format.Rate), muted, 11, false, 1)
		}
		for c := 0; c < 2; c++ {
			cy := waveY + (2*c+1)*waveH/4
			line(dc, waveX, cy, waveX+waveW, cy, edge, 1)
			a.text(dc, 27, cy-12, 32, 24, []string{"L", "R"}[c], blue, 17, true, 1)
			var outside, inside []Point
			for i, p := range e.wave.Peaks {
				x := waveX + int(float64(i)*waveW/float64(len(e.wave.Peaks)))
				h := max(1, int(p[c]*float32(waveH/4-16)))
				pts := []Point{{int32(x), int32(cy - h)}, {int32(x), int32(cy + h)}}
				if x >= x1 && x < x2 {
					inside = append(inside, pts...)
				} else {
					outside = append(outside, pts...)
				}
			}
			drawWaveSegments(dc, outside, rgb(49, 70, 95))
			color := blue
			if c == 1 {
				color = rgb(46, 221, 214)
			}
			drawWaveSegments(dc, inside, color)
		}
		line(dc, waveX, waveY+waveH/2, waveX+waveW, waveY+waveH/2, edge, 1)
		for i, x := range []int{x1, x2} {
			color := green
			if i == 1 {
				color = pink
			}
			line(dc, x, waveY, x, waveY+waveH, color, 3)
			fill(dc, max(waveX, min(waveX+waveW-12, x-6)), waveY, 12, 16, color)
			fill(dc, max(waveX, min(waveX+waveW-12, x-6)), waveY+waveH-16, 12, 16, color)
		}
		a.hit(waveX-8, waveY, waveW+16, waveH, "trimWave", 0)
	} else {
		a.text(dc, waveX, waveY, waveW, waveH, desc, muted, 20, true, 1)
	}
	a.box(dc, 12, 568, 1256, 148, "02  •  SELECTION / PREVIEW")
	a.text(dc, 30, 605, 240, 26, a.tr("START   ")+trimTime(e.start, e.wave.Format.Rate), green, 18, true, 0)
	a.text(dc, 315, 605, 240, 26, a.tr("END   ")+trimTime(e.end, e.wave.Format.Rate), pink, 18, true, 0)
	a.text(dc, 603, 605, 300, 26, a.tr("LENGTH   ")+trimTime(e.end-e.start, e.wave.Format.Rate), white, 18, true, 0)
	for i, d := range []int{-1000, -10, 10, 1000} {
		label := fmt.Sprintf("%+d ms", d)
		if d == 1000 || d == -1000 {
			label = fmt.Sprintf("%+d s", d/1000)
		}
		a.button(dc, 30+i*65, 637, 62, 29, label, "trimNudgeStart", d, false, green)
		a.button(dc, 315+i*65, 637, 62, 29, label, "trimNudgeEnd", d, false, pink)
	}
	playing, _ := a.playback.snapshot()
	a.button(dc, 603, 637, 140, 33, "▶  Preview", "trimPlay", 0, playing == e.path, blue)
	a.button(dc, 750, 637, 79, 33, "■ Stop", "trimStop", 0, false, red)
	a.button(dc, 836, 637, 100, 33, "Reset", "trimReset", 0, false, orange)
	label := "SAVE TRIMMED COPY"
	if e.saving {
		label = "SAVING…"
	}
	a.button(dc, 950, 627, 293, 51, label, "trimSave", 0, !e.saving, green)
	a.text(dc, 30, 679, 1205, 25, a.tr("Green = start    •    Pink = end    •    Nudge: ±10 ms / ±1 sec    •    Original always retained"), muted, 13, false, 0)
	_, status := a.playback.snapshot()
	notice := a.locale.status(e.notice)
	if status != "" && !e.saving {
		notice = a.locale.status(status) + "  |  " + notice
	}
	a.text(dc, 22, 728, 1230, 25, notice, white, 13, false, 0)
}
func (a *App) editorClick(x, y int) {
	if a.editor.advanced != nil {
		a.advancedClick(x, y)
		return
	}
	e := a.editor
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x < int(h.R.L) || x >= int(h.R.R) || y < int(h.R.T) || y >= int(h.R.B) {
			continue
		}
		if h.ID == "trimBack" {
			a.closeEditor()
			break
		}
		if h.ID == "trimStop" {
			a.playback.stop()
			break
		}
		if e.loading || e.saving || e.wave.Frames == 0 {
			break
		}
		switch h.ID {
		case "trimWave":
			a.playback.stop()
			d1, d2 := math.Abs(float64(x-e.xAt(e.start))), math.Abs(float64(x-e.xAt(e.end)))
			e.left = d1 < d2 || d1 == d2 && e.left
			a.drag = "trim"
			u("SetCapture", a.hwnd)
			a.editorMove(x)
		case "trimNudgeStart", "trimNudgeEnd":
			a.playback.stop()
			left := h.ID == "trimNudgeStart"
			target := e.end
			if left {
				target = e.start
			}
			step := int64(math.Round(float64(h.Index) * float64(e.wave.Format.Rate) / 1000))
			e.start, e.end = moveTrimMarker(e.start, e.end, e.wave.Frames, left, target+step)
		case "trimPlay":
			a.playback.startRange(e.path, a.settings.Output, e.start, e.end)
		case "trimReset":
			a.playback.stop()
			e.start = 0
			e.end = e.wave.Frames
		case "trimSave":
			a.playback.stop()
			e.saving = true
			e.notice = "Exporting without re-encoding…"
			start, end := e.start, e.end
			go func() { p, err := trimCopy(e.path, start, end); e.saved <- trimResult{p, err} }()
		}
		break
	}
	u("InvalidateRect", a.hwnd, 0, 0)
}
func (a *App) editorMove(x int) {
	if a.editor != nil && a.editor.advanced != nil {
		a.advancedMove(x)
		return
	}
	e := a.editor
	if e == nil || a.drag != "trim" {
		return
	}
	target := int64(math.Round(float64(x-waveX) / waveW * float64(e.wave.Frames)))
	e.start, e.end = moveTrimMarker(e.start, e.end, e.wave.Frames, e.left, target)
	u("InvalidateRect", a.hwnd, 0, 0)
}

// Draw a whole channel/color with one GDI pen and a batched call.
func drawWaveSegments(dc uintptr, pts []Point, color uintptr) {
	if len(pts) < 2 {
		return
	}
	counts := make([]uint32, len(pts)/2)
	for i := range counts {
		counts[i] = 2
	}
	pen := g("CreatePen", 0, 1, color)
	old := g("SelectObject", dc, pen)
	g("PolyPolyline", dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(unsafe.Pointer(&counts[0])), uintptr(len(counts)))
	runtime.KeepAlive(pts)
	runtime.KeepAlive(counts)
	g("SelectObject", dc, old)
	g("DeleteObject", pen)
}
