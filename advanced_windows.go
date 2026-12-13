package main

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type AdvancedEditor struct {
	samples, clipboard, undo     []float32
	bpm, pitch, mixGain          float64
	origin, span, cursor, anchor int64
	grid                         int // 0 off, 1 time, 2 beats
	dirty, playing               bool
	peak                         float32
	bpmManual                    bool
	done                         chan advancedResult
}
type advancedResult struct {
	samples     []float32
	start, end  int64
	selectRange bool
	bpm         float64
	notice      string
	err         error
	onlyBPM     bool
}

const advX, advW, advY, advH = 68, 1144, 210, 270

func (v *AdvancedEditor) total() int64 { return int64(len(v.samples) / 2) }
func (v *AdvancedEditor) bound() {
	n := v.total()
	v.span = max(1, min(n, v.span))
	v.origin = max(0, min(n-v.span, v.origin))
	v.cursor = max(0, min(n, v.cursor))
}
func (v *AdvancedEditor) xAt(f int64) int {
	return advX + int(math.Round(float64(f-v.origin)*advW/float64(max(1, v.span))))
}
func (v *AdvancedEditor) atX(x int) int64 {
	return max(0, min(v.total(), v.origin+int64(math.Round(float64(x-advX)*float64(v.span)/advW))))
}
func (a *App) advRefresh(e *TrimEditor) {
	v := e.advanced
	v.bound()
	e.wave.Frames = v.total()
	e.start = max(0, min(e.start, v.total()))
	e.end = max(e.start, min(e.end, v.total()))
	e.wave.Peaks = editPeaks(v.samples, v.origin, v.origin+v.span, advW)
}
func (a *App) advReplace(e *TrimEditor, s []float32, start, end int64) {
	v := e.advanced
	v.undo = v.samples
	v.samples = s
	v.dirty = true
	v.bpm = 0
	v.bpmManual = false
	v.peak = peakEdit(s)
	e.start = start
	e.end = end
	v.cursor = start
	a.advRefresh(e)
}
func (a *App) advancedTick(e *TrimEditor) {
	v := e.advanced
	p, _ := a.playback.snapshot()
	if v.playing {
		v.cursor = min(v.total(), a.playback.positionSnapshot())
		if p != e.path {
			v.playing = false
		}
	}
	select {
	case r := <-v.done:
		e.saving = false
		if r.err != nil {
			e.notice = r.err.Error()
			return
		}
		if r.onlyBPM {
			v.bpm = r.bpm
			v.bpmManual = false
		} else {
			oldBPM, manual := v.bpm, v.bpmManual
			if r.selectRange {
				a.advReplace(e, r.samples, r.start, r.end)
			} else {
				a.advReplace(e, r.samples, e.start, min(e.end, int64(len(r.samples)/2)))
			}
			if r.notice == "Pitch applied to selection" {
				v.pitch = 0
				v.bpm = oldBPM
				v.bpmManual = manual
			}
			if r.notice == "Normalized to -0.09 dBFS" {
				v.bpm = oldBPM
				v.bpmManual = manual
			}
		}
		e.notice = r.notice
	default:
	}
}
func (a *App) paintAdvanced(dc uintptr) {
	e := a.editor
	v := e.advanced
	rate := e.wave.Format.Rate
	n := v.total()
	a.hits = nil
	gradient(dc, 0, 0, W, H, rgb(17, 22, 34), bg)
	gradient(dc, 0, 0, W, 60, rgb(31, 40, 58), rgb(12, 17, 26))
	a.text(dc, 22, 5, 700, 48, a.tr("AYA Recorder  /  WAVE EDITOR"), white, 26, true, 0)
	a.button(dc, 1090, 12, 168, 34, "← Record studio", "trimBack", 0, false, blue)
	a.box(dc, 12, 70, 1256, 458, "01  •  TIMELINE / WAVE EDITOR")
	a.text(dc, 28, 106, 800, 26, filepath.Base(e.path), white, 17, true, 0)
	a.text(dc, 827, 106, 420, 26, fmt.Sprintf("%d Hz / %d BIT  •  %s", rate, e.wave.Format.Bits, trimTime(n, rate)), muted, 13, true, 2)
	a.button(dc, 28, 139, 92, 32, "Zoom +", "azoom", 1, false, blue)
	a.button(dc, 125, 139, 92, 32, "Zoom −", "azoom", -1, false, blue)
	a.button(dc, 222, 139, 78, 32, "Fit", "afit", 0, false, blue)
	a.button(dc, 305, 139, 50, 32, "◀", "apan", -1, false, blue)
	a.button(dc, 360, 139, 50, 32, "▶", "apan", 1, false, blue)
	gl := []string{"Grid: OFF", "Grid: TIME", "Grid: BEATS"}
	a.button(dc, 418, 139, 156, 32, gl[v.grid], "agrid", 0, v.grid != 0, pink)
	bpm := "BPM: —"
	if v.bpm > 0 {
		bpm = fmt.Sprintf("BPM: %.1f", v.bpm)
		if v.bpmManual {
			bpm += " M"
		}
	}
	a.text(dc, 584, 139, 128, 32, bpm, green, 18, true, 1)
	a.button(dc, 716, 139, 126, 32, "Detect BPM", "abpm", 0, false, green)
	a.button(dc, 847, 139, 45, 32, "−", "abpmstep", -1, false, green)
	a.button(dc, 896, 139, 45, 32, "+", "abpmstep", 1, false, green)
	a.text(dc, 948, 139, 286, 32, fmt.Sprintf("%.1f×  |  %s", float64(max(1, n))/float64(max(1, v.span)), trimTime(v.origin, rate)), muted, 13, true, 2)
	surface(dc, advX-2, advY-2, advW+4, advH+4, 6, rgb(12, 21, 35), black, edge)
	if n > 0 {
		x1, x2 := max(advX, min(advX+advW, v.xAt(e.start))), max(advX, min(advX+advW, v.xAt(e.end)))
		if x2 > x1 {
			fill(dc, x1, advY, x2-x1, advH, rgb(15, 48, 62))
		}
		// Time ruler uses human-readable steps, beat grid is anchored at time zero.
		raw := float64(v.span) / float64(rate) / 9
		step := math.Pow(10, math.Floor(math.Log10(max(raw, 0.000001))))
		for _, m := range []float64{1, 2, 5, 10} {
			if step*m >= raw {
				step *= m
				break
			}
		}
		tickFrames := max(int64(1), int64(math.Round(step*float64(rate))))
		for f := ((v.origin + tickFrames - 1) / tickFrames) * tickFrames; f <= v.origin+v.span; f += tickFrames {
			x := v.xAt(f)
			if v.grid == 1 {
				line(dc, x, advY, x, advY+advH, grid, 1)
			}
			line(dc, x, advY-8, x, advY, muted, 1)
			a.text(dc, max(advX-30, min(advX+advW-80, x-40)), advY-28, 80, 20, trimTime(f, rate), muted, 11, false, 1)
		}
		if v.grid == 2 && v.bpm > 0 {
			beat := 60 * float64(rate) / v.bpm
			stride := max(1, int(math.Ceil(float64(v.span)/beat/100)))
			for j := int64(math.Ceil(float64(v.origin) / beat)); float64(j)*beat <= float64(v.origin+v.span); j += int64(stride) {
				x := v.xAt(int64(math.Round(float64(j) * beat)))
				c := grid
				if j%4 == 0 {
					c = blendColor(pink, grid, .55)
				}
				line(dc, x, advY, x, advY+advH, c, 1)
			}
		}
		for c := 0; c < 2; c++ {
			cy := advY + (2*c+1)*advH/4
			line(dc, advX, cy, advX+advW, cy, edge, 1)
			if v.grid != 0 {
				for _, amp := range []float64{.25, .5, 1} {
					d := int(amp * float64(advH/4-9))
					line(dc, advX, cy-d, advX+advW, cy-d, grid, 1)
					line(dc, advX, cy+d, advX+advW, cy+d, grid, 1)
				}
			}
			a.text(dc, 27, cy-12, 32, 24, []string{"L", "R"}[c], blue, 17, true, 1)
			var inside, outside []Point
			for i, p := range e.wave.Peaks {
				x := advX + int(float64(i)*advW/float64(len(e.wave.Peaks)))
				h := max(1, int(min(1, p[c])*float32(advH/4-9)))
				pts := []Point{{int32(x), int32(cy - h)}, {int32(x), int32(cy + h)}}
				if x >= x1 && x < x2 {
					inside = append(inside, pts...)
				} else {
					outside = append(outside, pts...)
				}
			}
			drawWaveSegments(dc, outside, rgb(49, 70, 95))
			col := blue
			if c == 1 {
				col = rgb(46, 221, 214)
			}
			drawWaveSegments(dc, inside, col)
		}
		for i, f := range []int64{e.start, e.end} {
			if f >= v.origin && f <= v.origin+v.span {
				x := v.xAt(f)
				col := green
				if i == 1 {
					col = pink
				}
				line(dc, x, advY, x, advY+advH, col, 3)
				fill(dc, max(advX, min(advX+advW-12, x-6)), advY, 12, 14, col)
			}
		}
		cursor := v.cursor
		playing, _ := a.playback.snapshot()
		if playing == e.path {
			cursor = a.playback.positionSnapshot()
		}
		if cursor >= v.origin && cursor <= v.origin+v.span {
			x := v.xAt(cursor)
			line(dc, x, advY-8, x, advY+advH, orange, 2)
		}
		a.hit(advX, advY-32, advW, 32, "aseek", 0)
		a.hit(advX, advY, advW, advH, "aselect", 0)
	}
	// Overview scrollbar provides absolute navigation through the entire file.
	surface(dc, advX, 492, advW, 22, 5, rgb(19, 26, 40), black, edge)
	left := advX + int(float64(v.origin)*advW/float64(max(1, n)))
	w := max(3, int(float64(v.span)*advW/float64(max(1, n))))
	fill(dc, left+1, 494, min(w, advX+advW-left)-1, 18, rgb(46, 79, 111))
	a.hit(advX, 490, advW, 26, "aoverview", 0)
	a.box(dc, 12, 536, 1256, 210, "02  •  EDIT / PITCH MASTER / MIX")
	a.text(dc, 30, 572, 330, 24, a.tr("START   ")+trimTime(e.start, rate), green, 15, true, 0)
	a.text(dc, 360, 572, 325, 24, a.tr("END   ")+trimTime(e.end, rate), pink, 15, true, 0)
	a.text(dc, 690, 572, 300, 24, a.tr("LENGTH   ")+trimTime(e.end-e.start, rate), white, 15, true, 0)
	a.text(dc, 990, 572, 246, 24, trimTime(v.cursor, rate), orange, 15, true, 2)
	for i, b := range []struct{ l, id string }{{"▶ Play", "aplay"}, {"▶ Preview", "apreview"}, {"■ Stop", "astop"}, {"Copy", "acopy"}, {"Cut", "acut"}, {"Delete", "adelete"}, {"Paste", "apaste"}, {"Keep range", "atrim"}, {"Undo", "aundo"}, {"Select all", "aall"}} {
		accent := blue
		if b.id == "adelete" {
			accent = red
		}
		a.button(dc, 28+i*98, 601, 94, 34, b.l, b.id, 0, false, accent)
	}
	a.button(dc, 1012, 601, 230, 34, "APPLY CHANGES", "asave", 0, v.dirty, green)
	a.text(dc, 28, 641, 145, 35, a.tr("PITCH MASTER"), pink, 15, true, 0)
	a.button(dc, 175, 641, 43, 35, "−", "apitch", -1, false, pink)
	a.text(dc, 221, 641, 84, 35, fmt.Sprintf("%+.0f st", v.pitch), white, 18, true, 1)
	a.button(dc, 309, 641, 43, 35, "+", "apitch", 1, false, pink)
	a.button(dc, 358, 641, 140, 35, "Apply pitch", "apitchapply", 0, v.pitch != 0, pink)
	a.text(dc, 514, 641, 70, 35, a.tr("MIX"), orange, 15, true, 0)
	a.button(dc, 590, 641, 45, 35, "−", "amixgain", -1, false, orange)
	a.text(dc, 638, 641, 78, 35, fmt.Sprintf("%+.0f dB", v.mixGain), white, 15, true, 1)
	a.button(dc, 720, 641, 45, 35, "+", "amixgain", 1, false, orange)
	a.button(dc, 770, 641, 220, 35, "+ Import WAV / Mix", "amixfile", 0, false, orange)
	a.button(dc, 995, 641, 247, 35, "Mix clipboard", "amixclip", 0, false, orange)
	a.button(dc, 28, 682, 150, 29, "Save range", "asaverange", 0, false, green)
	a.button(dc, 184, 682, 142, 29, "Normalize", "anormalize", 0, false, orange)
	peak := fmt.Sprintf("PEAK: %.1f dBFS", 20*math.Log10(max(1e-10, float64(v.peak))))
	col := muted
	if v.peak > 1 {
		col = red
		peak += "  •  CLIP"
	}
	a.text(dc, 335, 682, 235, 29, peak, col, 13, true, 0)
	a.text(dc, 575, 682, 662, 29, a.tr("Ruler = seek  •  Del / Backspace = delete"), muted, 12, false, 0)
	notice := a.locale.status(e.notice)
	_, status := a.playback.snapshot()
	if e.saving {
		notice = a.tr("Processing…")
	} else if status != "" {
		notice = a.locale.status(status) + "  |  " + notice
	}
	a.text(dc, 30, 714, 1207, 24, notice, white, 13, false, 0)
}
func (a *App) advPlay(e *TrimEditor, start, end int64) {
	v := e.advanced
	if start >= end {
		a.playback.stop()
		v.playing = false
		return
	}
	v.cursor = start
	v.playing = true
	a.playback.startSamples(e.path, a.settings.Output, v.samples, e.wave.Format.Rate, start, end)
}
func (a *App) advancedClick(x, y int) {
	e := a.editor
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x < int(h.R.L) || x >= int(h.R.R) || y < int(h.R.T) || y >= int(h.R.B) {
			continue
		}
		if e.saving {
			break
		}
		if h.ID == "trimBack" {
			if !a.confirmEditClose() {
				break
			}
			a.closeEditor()
			break
		}
		a.advancedAction(e, h.ID, h.Index, x)
		break
	}
	u("InvalidateRect", a.hwnd, 0, 0)
}
func (a *App) advancedAction(e *TrimEditor, id string, index, x int) {
	v := e.advanced
	n := v.total()
	rate := e.wave.Format.Rate
	switch id {
	case "azoom":
		center := v.cursor
		if center < v.origin || center > v.origin+v.span {
			center = v.origin + v.span/2
		}
		if index > 0 {
			v.span = max(int64(1), v.span/2)
		} else {
			v.span = min(n, v.span*2)
		}
		v.origin = center - v.span/2
		a.advRefresh(e)
	case "afit":
		v.origin = 0
		v.span = n
		a.advRefresh(e)
	case "apan":
		v.origin += int64(index) * max(int64(1), v.span/2)
		a.advRefresh(e)
	case "aoverview":
		v.origin = int64(float64(x-advX)/advW*float64(n)) - v.span/2
		a.advRefresh(e)
	case "agrid":
		v.grid = (v.grid + 1) % 3
		if v.grid == 2 && v.bpm == 0 {
			v.bpm = 120
			v.bpmManual = true
			e.notice = "Beat grid: manual 120 BPM"
		}
	case "abpm":
		e.saving = true
		go func(s []float32) {
			v.done <- advancedResult{bpm: estimateBPM(s, rate), onlyBPM: true, notice: "BPM estimate updated"}
		}(v.samples)
	case "abpmstep":
		if v.bpm == 0 {
			v.bpm = 120
		}
		v.bpm = max(20, min(300, v.bpm+float64(index)))
		v.bpmManual = true
	case "aseek":
		p, _ := a.playback.snapshot()
		v.cursor = v.atX(x)
		if p == e.path {
			a.advPlay(e, v.cursor, n)
		}
	case "aselect":
		a.playback.stop()
		v.playing = false
		v.anchor = v.atX(x)
		v.cursor = v.anchor
		if math.Abs(float64(x-v.xAt(e.start))) <= 10 {
			a.drag = "advStart"
		} else if math.Abs(float64(x-v.xAt(e.end))) <= 10 {
			a.drag = "advEnd"
		} else {
			e.start = v.anchor
			e.end = v.anchor
			a.drag = "advRange"
		}
		u("SetCapture", a.hwnd)
	case "aplay":
		if v.cursor >= n {
			v.cursor = 0
		}
		a.advPlay(e, v.cursor, n)
	case "apreview":
		a.advPlay(e, e.start, e.end)
	case "astop":
		p, _ := a.playback.snapshot()
		if p == e.path {
			v.cursor = a.playback.positionSnapshot()
		}
		a.playback.stop()
		v.playing = false
	case "acopy":
		if e.end > e.start {
			v.clipboard = copyFrames(v.samples, e.start, e.end)
			e.notice = "Copied selection"
		}
	case "acut":
		if e.end > e.start && e.end-e.start < n {
			a.playback.stop()
			v.playing = false
			v.clipboard = copyFrames(v.samples, e.start, e.end)
			a.advReplace(e, spliceFrames(v.samples, e.start, e.end, nil), e.start, e.start)
			e.notice = "Cut selection"
		}
	case "adelete":
		if s, ok := deleteSelection(v.samples, e.start, e.end); ok {
			a.playback.stop()
			v.playing = false
			a.advReplace(e, s, e.start, e.start)
			e.notice = "Deleted selection"
		} else {
			e.notice = "Select a non-empty range"
		}
	case "apaste":
		if len(v.clipboard) > 0 && n+int64(len(v.clipboard)/2) <= maxEditFrames {
			a.playback.stop()
			v.playing = false
			p := v.cursor
			a.advReplace(e, spliceFrames(v.samples, p, p, v.clipboard), p, p+int64(len(v.clipboard)/2))
			e.notice = "Pasted at cursor"
		} else {
			e.notice = "Clipboard empty or edit too large"
		}
	case "atrim":
		if e.end > e.start {
			a.playback.stop()
			v.playing = false
			s := copyFrames(v.samples, e.start, e.end)
			v.origin = 0
			v.span = int64(len(s) / 2)
			a.advReplace(e, s, 0, int64(len(s)/2))
			e.notice = "Kept selected range"
		}
	case "aall":
		e.start = 0
		e.end = n
	case "aundo":
		if v.undo != nil {
			a.playback.stop()
			v.playing = false
			v.samples, v.undo = v.undo, v.samples
			v.dirty = true
			v.bpm = 0
			v.bpmManual = false
			v.peak = peakEdit(v.samples)
			e.start = 0
			e.end = v.total()
			a.advRefresh(e)
			e.notice = "Undo / redo"
		}
	case "apitch":
		v.pitch = max(-12, min(12, v.pitch+float64(index)))
	case "apitchapply":
		if v.pitch != 0 && e.end > e.start {
			a.playback.stop()
			v.playing = false
			e.saving = true
			s, start, end, semi := v.samples, e.start, e.end, v.pitch
			go func() {
				part := pitchFrames(s[start*2:end*2], rate, semi)
				v.done <- advancedResult{samples: spliceFrames(s, start, end, part), notice: "Pitch applied to selection"}
			}()
		}
	case "amixgain":
		v.mixGain = max(-60, min(12, v.mixGain+float64(index)))
	case "amixfile":
		path := chooseEditWAV(a.hwnd)
		if path != "" {
			a.playback.stop()
			v.playing = false
			e.saving = true
			s, at, gain := v.samples, v.cursor, float32(math.Pow(10, v.mixGain/20))
			go func() {
				clip, f, err := readEdit(path, e.cancel)
				if err == nil {
					clip, err = resampleFrames(clip, f.Rate, rate)
				}
				if err == nil && at+int64(len(clip)/2) > maxEditFrames {
					err = errEditLarge
				}
				var out []float32
				if err == nil {
					out = mixFrames(s, clip, at, gain)
				}
				v.done <- advancedResult{samples: out, err: err, notice: "WAV mixed at cursor", selectRange: true, start: at, end: at + int64(len(clip)/2)}
			}()
		}
	case "amixclip":
		if len(v.clipboard) > 0 && v.cursor+int64(len(v.clipboard)/2) <= maxEditFrames {
			a.playback.stop()
			v.playing = false
			at := v.cursor
			a.advReplace(e, mixFrames(v.samples, v.clipboard, at, float32(math.Pow(10, v.mixGain/20))), at, at+int64(len(v.clipboard)/2))
			e.notice = "Clipboard mixed at cursor"
		} else {
			e.notice = "Clipboard empty or edit too large"
		}
	case "anormalize":
		if v.peak > 0 {
			a.playback.stop()
			v.playing = false
			e.saving = true
			s := v.samples
			gain := float32(.99) / v.peak
			go func() {
				o := make([]float32, len(s))
				for i, x := range s {
					o[i] = x * gain
				}
				v.done <- advancedResult{samples: o, notice: "Normalized to -0.09 dBFS"}
			}()
		}
	case "asave", "asaverange":
		a.playback.stop()
		v.playing = false
		s := v.samples
		path := e.path
		bits := e.wave.Format.Bits
		if len(s) == 0 {
			e.notice = "Empty edit: undo or paste before saving"
			break
		}
		start, end := e.start, e.end
		if id == "asaverange" {
			if start >= end {
				e.notice = "Select a non-empty range"
				break
			}
			s = s[start*2 : end*2]
		}
		if bits != 32 && peakEdit(s) > 1 {
			e.notice = "PCM would clip. Normalize before saving."
			break
		}
		e.saving = true
		e.saveRange = id == "asaverange"
		raw := id == "asaverange" && v.undo == nil && !v.dirty && trimFormat(e.wave.Format)
		go func() {
			var p string
			var err error
			if raw {
				p, err = trimCopy(path, start, end)
			} else {
				p, err = saveEdit(path, s, rate, bits)
			}
			e.saved <- trimResult{p, err}
		}()

	}
}
func (a *App) advancedMove(x int) {
	e := a.editor
	v := e.advanced
	p := v.atX(x)
	switch a.drag {
	case "advStart":
		e.start = min(p, e.end)
	case "advEnd":
		e.end = max(p, e.start)
	case "advRange":
		e.start = min(v.anchor, p)
		e.end = max(v.anchor, p)
	default:
		return
	}
	u("InvalidateRect", a.hwnd, 0, 0)
}

// Native Unicode file chooser (OPENFILENAMEW x64 layout).
func chooseEditWAV(owner uintptr) string {
	type ofn struct {
		Size                      uint32
		Owner, Instance           uintptr
		Filter, CustomFilter      *uint16
		MaxCustom, FilterIndex    uint32
		File                      *uint16
		MaxFile                   uint32
		FileTitle                 *uint16
		MaxFileTitle              uint32
		InitialDir, Title         *uint16
		Flags                     uint32
		FileOffset, FileExtension uint16
		DefExt                    *uint16
		CustData, Hook            uintptr
		Template                  *uint16
		Reserved                  uintptr
		Reserved32, FlagsEx       uint32
	}
	buf := make([]uint16, 32768)
	filter := []uint16{'W', 'A', 'V', ' ', 'a', 'u', 'd', 'i', 'o', 0, '*', '.', 'w', 'a', 'v', 0, 0}
	o := ofn{Owner: owner, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), Flags: 0x1000 | 0x800 | 0x8 | 0x80000}
	o.Size = uint32(unsafe.Sizeof(o))
	r, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(buf)
	runtime.KeepAlive(filter)
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func (a *App) confirmEditClose() bool {
	e := a.editor
	if e == nil || e.advanced == nil || !e.advanced.dirty {
		return true
	}
	msg := wide(a.tr("Discard unsaved editor changes?"))
	title := wide("AYA Recorder")
	ok := u("MessageBoxW", a.hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x124)
	runtime.KeepAlive(msg)
	runtime.KeepAlive(title)
	return ok == 6
}
