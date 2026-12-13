package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var msimg = syscall.NewLazyDLL("msimg32.dll")
var dwm = syscall.NewLazyDLL("dwmapi.dll")

var procCache = map[string]*syscall.LazyProc{}

//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	key := d.Name + "!" + n
	p := procCache[key]
	if p == nil {
		p = d.NewProc(n)
		procCache[key] = p
	}
	r, _, _ := p.Call(a...)
	return r
}

//go:uintptrescapes
func u(n string, a ...uintptr) uintptr { return call(user, n, a...) }

//go:uintptrescapes
func g(n string, a ...uintptr) uintptr { return call(gdi, n, a...) }

//go:uintptrescapes
func sh(n string, a ...uintptr) uintptr { return call(shell, n, a...) }

//go:uintptrescapes
func k(n string, a ...uintptr) uintptr { return call(kernel, n, a...) }

type Rect struct{ L, T, R, B int32 }
type Point struct{ X, Y int32 }
type Message struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             Point
	Private        uint32
}
type Paint struct {
	DC                 uintptr
	Erase              int32
	R                  Rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type WndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}
type Browse struct {
	Owner, Root     uintptr
	Display, Title  *uint16
	Flags           uint32
	Callback, Param uintptr
	Image           int32
}

const W = 1280
const H = 760

func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

var bg = rgb(8, 10, 16)
var panel = rgb(20, 25, 36)
var edge = rgb(61, 72, 94)
var white = rgb(245, 249, 255)
var muted = rgb(158, 174, 197)
var blue = rgb(40, 175, 255)
var pink = rgb(246, 78, 223)
var green = rgb(64, 242, 144)
var red = rgb(255, 68, 96)
var orange = rgb(255, 170, 72)
var grid = rgb(36, 45, 61)
var black = rgb(10, 14, 23)

type Settings struct {
	Folder, Source, Output string
	Bits, Pair             int
	RecordOnSound          bool
	Language               string
	VSTFolders             []string
	P                      Params
}
type Entry struct {
	Path, Name string
	Size       int64
	Date       time.Time
}
type Hit struct {
	R     Rect
	ID    string
	Index int
}
type App struct {
	hwnd                 uintptr
	engine               *Engine
	settings             Settings
	config               string
	sourceSet            bool
	selected             int
	history              []Entry
	hits                 []Hit
	drag                 string
	dragIndex            int
	lastSaved            string
	lastScan             time.Time
	fonts                map[int]uintptr
	w, h                 int
	notice               string
	autoSourceID         string
	pendingSource        bool
	pendingVersion       int
	historyStart         int
	playback             Playback
	paintedHistory       []Entry
	pendingRecord        bool
	pendingRecordVersion int
	hoverX, hoverY       int
	trackingMouse        bool
	editor               *TrimEditor
	settingsPage         bool
	vstPage              bool
	vstCatalog           []vstEntry
	vstScan              chan []vstEntry
	fxPending            bool
	fxVersion            int
	locale               locale
}

var app *App

func defaultSettings() (Settings, string) {
	home, _ := os.UserHomeDir()
	base, _ := os.UserConfigDir()
	cfg := filepath.Join(base, "AYA Recorder", "native-settings.json")
	s := Settings{Folder: filepath.Join(home, "Documents", "AYA Recorder"), Bits: 32, P: Params{Volume: -12}}
	if b, e := os.ReadFile(cfg); e == nil {
		_ = json.Unmarshal(b, &s)
	} else if b, e := os.ReadFile(filepath.Join(filepath.Dir(cfg), "settings.json")); e == nil {
		var old struct {
			Folder  string  `json:"save_folder"`
			Gain    float64 `json:"gain_db"`
			Low     float64 `json:"low_db"`
			Mid     float64 `json:"mid_db"`
			High    float64 `json:"high_db"`
			Subtype string  `json:"subtype"`
		}
		if json.Unmarshal(b, &old) == nil {
			if old.Folder != "" {
				s.Folder = old.Folder
			}
			s.P.Gain = old.Gain
			s.P.EQ = [4]float64{old.Low, old.Mid, old.Mid, old.High}
			if old.Subtype == "PCM_16" {
				s.Bits = 16
			}
			if old.Subtype == "PCM_24" {
				s.Bits = 24
			}
		}
	}

	if s.Bits != 16 && s.Bits != 24 && s.Bits != 32 {
		s.Bits = 32
	}
	if s.Folder == "" {
		s.Folder = filepath.Join(home, "Documents", "AYA Recorder")
	}
	s.Language = validLanguage(s.Language)
	return s, cfg
}
func (a *App) save() {
	_ = os.MkdirAll(filepath.Dir(a.config), 0755)
	b, _ := json.MarshalIndent(a.settings, "", "  ")
	if e := os.WriteFile(a.config, b, 0644); e != nil {
		a.notice = e.Error()
	}
}
func (a *App) send(c Command) bool {
	select {
	case <-a.engine.done:
		a.notice = "Audio engine stopped"
		return false
	default:
		select {
		case a.engine.cmd <- c:
			return true
		default:
			a.notice = "Audio engine busy"
			return false
		}
	}
}
func (a *App) params() { a.send(Command{Kind: "params", P: a.settings.P}) }
func (a *App) scan() {
	a.lastScan = time.Now()
	selectedPath := ""
	if a.selected >= 0 && a.selected < len(a.history) {
		selectedPath = a.history[a.selected].Path
	}
	list, _ := os.ReadDir(a.settings.Folder)
	var h []Entry
	for _, f := range list {
		if f.IsDir() || !strings.EqualFold(filepath.Ext(f.Name()), ".wav") {
			continue
		}
		if i, e := f.Info(); e == nil {
			h = append(h, Entry{filepath.Join(a.settings.Folder, f.Name()), f.Name(), i.Size(), i.ModTime()})
		}
	}
	sort.Slice(h, func(i, j int) bool { return h[i].Date.After(h[j].Date) })
	a.history = h
	a.selected = -1
	for i := range h {
		if h[i].Path == selectedPath {
			a.selected = i
			break
		}
	}
	a.historyStart = min(a.historyStart, max(0, len(h)-7))
}
func (a *App) selectPath(path string) {
	a.selected = -1
	for i, f := range a.history {
		if f.Path == path {
			a.selected = i
			break
		}
	}
}
func (a *App) font(size int, bold bool) uintptr {
	key := size
	if bold {
		key = -size
	}
	if f := a.fonts[key]; f != 0 {
		return f
	}
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	name := wide("Segoe UI")
	f := g("CreateFontW", uintptr(-size), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	a.fonts[key] = f
	return f
}
func rect(x, y, w, h int) Rect { return Rect{int32(x), int32(y), int32(x + w), int32(y + h)} }
func fill(dc uintptr, x, y, w, h int, c uintptr) {
	r := rect(x, y, w, h)
	b := g("CreateSolidBrush", c)
	u("FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
	g("DeleteObject", b)
}

type gradientVertex struct {
	X, Y       int32
	R, G, B, A uint16
}

func gradient(dc uintptr, x, y, w, h int, top, bottom uintptr) {
	if w <= 0 || h <= 0 {
		return
	}
	vertex := func(x, y int, c uintptr) gradientVertex {
		return gradientVertex{int32(x), int32(y), uint16(c&255) << 8, uint16((c>>8)&255) << 8, uint16((c>>16)&255) << 8, 0}
	}
	vs := [2]gradientVertex{vertex(x, y, top), vertex(x+w, y+h, bottom)}
	mesh := [2]uint32{0, 1}
	if call(msimg, "GradientFill", dc, uintptr(unsafe.Pointer(&vs[0])), 2, uintptr(unsafe.Pointer(&mesh[0])), 1, 1) == 0 {
		fill(dc, x, y, w, h, bottom)
	}
	runtime.KeepAlive(vs)
	runtime.KeepAlive(mesh)
}

// inset body, top sheen and thin illuminated border; native GDI rendering.
func surface(dc uintptr, x, y, w, h, rad int, top, bottom, border uintptr) {
	round(dc, x, y, w, h, rad, bottom, border)
	inset := max(2, rad/2)
	if w > 2*inset && h > 2*inset {
		gradient(dc, x+2, y+inset, w-4, h-2*inset, top, bottom)
		line(dc, x+inset, y+2, x+w-inset, y+2, blendColor(top, white, .16), 1)
	}
}
func round(dc uintptr, x, y, w, h, rad int, c, border uintptr) {
	b := g("CreateSolidBrush", c)
	p := g("CreatePen", 0, 1, border)
	ob := g("SelectObject", dc, b)
	op := g("SelectObject", dc, p)
	g("RoundRect", dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h), uintptr(rad), uintptr(rad))
	g("SelectObject", dc, ob)
	g("SelectObject", dc, op)
	g("DeleteObject", b)
	g("DeleteObject", p)
}
func line(dc uintptr, x, y, x2, y2 int, c uintptr, width int) {
	p := g("CreatePen", 0, uintptr(width), c)
	o := g("SelectObject", dc, p)
	g("MoveToEx", dc, uintptr(x), uintptr(y), 0)
	g("LineTo", dc, uintptr(x2), uintptr(y2))
	g("SelectObject", dc, o)
	g("DeleteObject", p)
}
func polyline(dc uintptr, pts []Point, c uintptr, width int) {
	if len(pts) < 2 {
		return
	}
	p := g("CreatePen", 0, uintptr(width), c)
	old := g("SelectObject", dc, p)
	g("Polyline", dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	runtime.KeepAlive(pts)
	g("SelectObject", dc, old)
	g("DeleteObject", p)
}
func circle(dc uintptr, x, y, r int, c, border uintptr) {
	b := g("CreateSolidBrush", c)
	p := g("CreatePen", 0, 1, border)
	ob := g("SelectObject", dc, b)
	op := g("SelectObject", dc, p)
	g("Ellipse", dc, uintptr(x-r), uintptr(y-r), uintptr(x+r), uintptr(y+r))
	g("SelectObject", dc, ob)
	g("SelectObject", dc, op)
	g("DeleteObject", b)
	g("DeleteObject", p)
}
func (a *App) text(dc uintptr, x, y, w, h int, s string, c uintptr, size int, bold bool, align uint32) {
	r := rect(x, y, w, h)
	f := a.font(size, bold)
	old := g("SelectObject", dc, f)
	g("SetBkMode", dc, 1)
	g("SetTextColor", dc, c)
	p := wide(s)
	u("DrawTextW", dc, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), uintptr(align|0x20|0x4|0x800|0x8000))
	runtime.KeepAlive(p)
	g("SelectObject", dc, old)
}
func (a *App) hit(x, y, w, h int, id string, i int) {
	a.hits = append(a.hits, Hit{rect(x, y, w, h), id, i})
}
func (a *App) label(dc uintptr, x, y, w int, s string) {
	a.text(dc, x, y, w, 20, a.tr(s), muted, 13, true, 0)
}
func (a *App) box(dc uintptr, x, y, w, h int, title string) {
	round(dc, x+2, y+3, w, h, 15, rgb(3, 5, 10), rgb(3, 5, 10))
	surface(dc, x, y, w, h, 15, rgb(30, 37, 51), panel, edge)
	accent := blue
	if strings.HasPrefix(title, "04") {
		accent = red
	}
	if strings.HasPrefix(title, "05") {
		accent = green
	}
	if strings.HasPrefix(title, "07") {
		accent = pink
	}
	if strings.HasPrefix(title, "08") {
		accent = orange
	}
	if strings.HasPrefix(title, "03") {
		accent = orange
	}
	round(dc, x+13, y+12, 4, 19, 3, accent, accent)
	a.text(dc, x+23, y+8, w-38, 25, a.tr(title), white, 16, true, 0)
	line(dc, x+14, y+35, x+w-14, y+35, blendColor(edge, panel, .45), 1)
}
func (a *App) hovered(x, y, w, h int) bool {
	return a.hoverX >= x && a.hoverX < x+w && a.hoverY >= y && a.hoverY < y+h
}
func (a *App) button(dc uintptr, x, y, w, h int, s, id string, i int, active bool, accent uintptr) {
	top, bottom, border, fg := rgb(48, 58, 77), rgb(25, 31, 43), edge, white
	hover := a.hovered(x, y, w, h)
	if active {
		top = blendColor(accent, black, .30)
		bottom = blendColor(accent, black, .68)
		border = accent
	} else if hover {
		top = blendColor(top, accent, .25)
		bottom = blendColor(bottom, accent, .15)
		border = accent
	}
	if id == "record" && !active {
		top = rgb(88, 30, 46)
		bottom = rgb(47, 18, 29)
		border = red
		fg = rgb(255, 211, 219)
	}
	if id == "rowPlay" && !active {
		fg = blue
	}
	if id == "rowStop" || id == "playStop" || id == "stop" {
		fg = red
	}
	if id == "rowRename" {
		fg = orange
	}
	if id == "recordOnSound" && active {
		fg = green
	}
	surface(dc, x, y, w, h, 8, top, bottom, border)
	if active || id == "record" {
		line(dc, x+7, y+h-3, x+w-7, y+h-3, accent, 2)
	}
	size := 14
	if h >= 40 || id == "editorOpen" || id == "settingsOpen" {
		size = 17
	}
	if id == "record" {
		size = 18
		if s == "×  CANCEL" || a.settings.Language == "ru" {
			size = 13
		}
	}
	if id == "recordOnSound" {
		size = 13
	}
	if id == "rowPlay" || id == "rowStop" || id == "rowRename" {
		size = 15
	}
	a.text(dc, x+3, y, w-6, h, a.tr(s), fg, size, true, 1)
	a.hit(x, y, w, h, id, i)
}
func (a *App) selectBox(dc uintptr, x, y, w, h int, s, id string) {
	border := edge
	if a.hovered(x, y, w, h) {
		border = blue
	}
	surface(dc, x, y, w, h, 8, rgb(19, 26, 40), black, border)
	a.text(dc, x+10, y, w-39, h, s, white, 14, true, 0)
	line(dc, x+w-29, y+6, x+w-29, y+h-6, grid, 1)
	a.text(dc, x+w-26, y, 22, h, "▾", blue, 17, true, 1)
	a.hit(x, y, w, h, id, 0)
}
func (a *App) meter(dc uintptr, x, y, w int, name string, v float64) {
	accent := blue
	if strings.HasPrefix(name, "REC") {
		accent = pink
	}
	a.text(dc, x, y, 58, 19, name, accent, 13, true, 0)
	db := 20 * math.Log10(math.Max(v, 1e-6))
	n := 40
	active := meterSegments(v, n)
	step := float64(w-125) / float64(n)
	round(dc, x+54, y-1, w-117, 21, 6, black, grid)
	for i := 0; i < n; i++ {
		col := green
		if i < 32 {
			col = blendColor(rgb(15, 159, 102), green, float64(i)/31)
		} else if i < 37 {
			col = rgb(251, 218, 78)
		} else {
			col = red
		}
		if i >= active {
			col = blendColor(col, black, .88)
		}
		xx := x + 58 + int(float64(i)*step)
		ww := max(1, int(step)-2)
		fill(dc, xx, y+3, ww, 13, col)
		if i < active {
			fill(dc, xx, y+3, ww, 2, blendColor(col, white, .38))
		}
	}
	val := fmt.Sprintf("%.1f", db)
	if v < .000001 {
		val = "−∞"
	}
	col := white
	if v >= 1 {
		col = red
	}
	a.text(dc, x+w-65, y, 65, 19, val+" dB", col, 12, true, 2)
}
func (a *App) slider(dc uintptr, x, y, w int, val, lo, hi float64, id string, c uintptr) {
	round(dc, x-5, y+7, w+10, 15, 12, black, edge)
	p := max(0, min(w, int((val-lo)/(hi-lo)*float64(w))))
	if p > 0 {
		gradient(dc, x, y+11, p, 7, blendColor(c, white, .3), blendColor(c, black, .24))
	}
	circle(dc, x+p, y+14, 11, blendColor(c, black, .68), c)
	circle(dc, x+p, y+14, 8, rgb(65, 81, 104), white)
	circle(dc, x+p, y+14, 4, c, c)
	a.hit(x-9, y, w+18, 30, id, 0)
}
func (a *App) knob(dc uintptr, x, y, r int, val, lo, hi float64, label, id string, index int, c uintptr) {
	circle(dc, x, y+2, r+4, rgb(5, 8, 13), edge)
	circle(dc, x, y, r+1, black, grid)
	f := math.Max(0, math.Min(1, (val-lo)/(hi-lo)))
	for i := 0; i <= 36; i++ {
		ang := (135 + 270*float64(i)/36) * math.Pi / 180
		col := grid
		if float64(i)/36 <= f {
			col = blendColor(c, white, float64(i)/36*.22)
		}
		line(dc, x+int(float64(r-5)*math.Cos(ang)), y+int(float64(r-5)*math.Sin(ang)), x+int(float64(r-1)*math.Cos(ang)), y+int(float64(r-1)*math.Sin(ang)), col, 3)
	}
	circle(dc, x, y, r-9, rgb(12, 17, 26), edge)
	circle(dc, x, y-1, r-12, rgb(67, 78, 97), rgb(103, 117, 140))
	circle(dc, x, y+1, r-15, rgb(35, 44, 59), rgb(45, 56, 74))
	ang := (135 + 270*f) * math.Pi / 180
	line(dc, x+int(5*math.Cos(ang)), y+int(5*math.Sin(ang)), x+int(float64(r-13)*math.Cos(ang)), y+int(float64(r-13)*math.Sin(ang)), white, 3)
	a.text(dc, x-41, y-r-23, 82, 20, label, white, 13, true, 1)
	a.text(dc, x-41, y+r+5, 82, 22, fmt.Sprintf("%+.1f", val), c, 16, true, 1)
	a.hit(x-r-6, y-r-6, 2*r+12, 2*r+12, id, index)
}
func fmtBytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	}
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f KB", float64(n)/1024)
}
func (a *App) deviceName(id string, ds []Device) string {
	for _, d := range ds {
		if d.ID == id {
			return d.Name
		}
	}
	return a.tr("Choose device")
}
func (a *App) paint(dc uintptr, s Snapshot) {
	if a.vstPage {
		a.paintVST(dc, s)
		return
	}
	if a.settingsPage {
		a.paintSettings(dc, s)
		return
	}
	if a.editor != nil {
		a.paintEditor(dc)
		return
	}
	a.hits = nil
	gradient(dc, 0, 0, W, H, rgb(17, 22, 34), bg)
	gradient(dc, 0, 0, W, 47, rgb(31, 40, 58), rgb(12, 17, 26))
	line(dc, 0, 46, W, 46, edge, 1)
	for i, v := range []int{8, 16, 24, 13, 20} {
		round(dc, 18+i*6, 24-v/2, 4, v, 3, blendColor(blue, pink, float64(i)/4), blendColor(blue, pink, float64(i)/4))
	}
	a.text(dc, 53, 4, 225, 38, "AYA Recorder", white, 28, true, 0)
	a.button(dc, 300, 5, 205, 37, "VST plugins ▾", "vstList", 0, false, pink)
	a.button(dc, 513, 5, 52, 37, "+", "vstFolder", 0, true, green)
	a.button(dc, 573, 5, 156, 37, fmt.Sprintf("FX  %d / 8", len(s.FX)), "vstRack", 0, len(s.FX) > 0, pink)
	a.button(dc, 737, 5, 252, 37, "EDITOR", "editorOpen", 0, true, pink)
	a.button(dc, 997, 5, 263, 37, "SETTINGS", "settingsOpen", 0, true, blue)
	a.box(dc, 12, 51, 400, 183, "01  •  SOURCE / FORMAT")
	a.label(dc, 27, 87, 360, "CAPTURE DEVICE  •  INPUT OR OUTPUT")
	name := a.deviceName(a.settings.Source, s.Devices)
	for _, d := range s.Devices {
		if d.ID == a.settings.Source && d.Loop {
			name = a.tr("OUTPUT / ") + name
		}
	}
	a.selectBox(dc, 27, 106, 370, 31, name, "source")
	a.label(dc, 27, 145, 100, "SAMPLE RATE")
	surface(dc, 27, 165, 115, 29, 7, rgb(18, 30, 45), black, edge)
	a.text(dc, 35, 165, 100, 29, fmt.Sprintf("%d Hz", s.Rate), blue, 17, true, 0)
	a.label(dc, 150, 145, 150, "WAV FORMAT / BIT")
	for i, v := range []int{16, 24, 32} {
		label := fmt.Sprint(v)
		if v == 32 {
			label = "32F"
		}
		a.button(dc, 150+i*49, 165, 46, 29, label, "quickFormat", v, a.settings.Bits == v, blue)
	}
	a.label(dc, 305, 145, 85, "CHANNELS")
	pair := fmt.Sprintf("%d / %d", a.settings.Pair+1, a.settings.Pair+2)
	if s.Channels == 1 {
		pair = a.tr("Mono ×2")
	}
	a.selectBox(dc, 305, 165, 92, 29, pair, "pair")
	desc := fmt.Sprintf("WAV PCM %d-bit  •  WASAPI", a.settings.Bits)
	if a.settings.Bits == 32 {
		desc = "WAV 32-bit float  •  WASAPI"
	}
	if s.Recording || s.WaitingForSound || a.pendingRecord {
		desc += a.tr("  •  LOCKED")
	}
	a.text(dc, 27, 201, 370, 23, desc, muted, 12, false, 0)
	a.box(dc, 423, 51, 464, 183, "02  •  LIVE LEVEL / dBFS")
	signal := "NO SIGNAL"
	sigColor := muted
	if s.Active && math.Max(s.In[0], s.In[1]) > .0001 {
		signal = "SIGNAL"
		sigColor = green
	}
	a.text(dc, 700, 61, 170, 24, "● "+a.tr(signal), sigColor, 13, true, 2)
	a.meter(dc, 440, 92, 429, "IN L", s.In[0])
	a.meter(dc, 440, 118, 429, "IN R", s.In[1])
	line(dc, 440, 145, 869, 145, edge, 1)
	a.meter(dc, 440, 154, 429, "REC L", s.Out[0])
	a.meter(dc, 440, 180, 429, "REC R", s.Out[1])
	a.text(dc, 440, 205, 429, 18, a.tr("IN: before processing   /   REC: after EQ & gain"), muted, 12, false, 0)
	a.box(dc, 898, 51, 370, 183, "03  •  INPUT GAIN")
	a.text(dc, 1110, 60, 143, 25, fmt.Sprintf("%+.1f dB", a.settings.P.Gain), blue, 22, true, 2)
	a.slider(dc, 922, 104, 320, a.settings.P.Gain, -24, 24, "gain", blue)
	for i, v := range []string{"−24", "−12", "0", "+12", "+24"} {
		a.text(dc, 910+i*80, 133, 44, 18, v, muted, 11, false, 1)
	}
	a.text(dc, 922, 151, 110, 22, a.tr("BALANCE L / R"), muted, 11, true, 0)
	a.slider(dc, 1042, 149, 200, a.settings.P.Balance, -1, 1, "balance", orange)
	a.button(dc, 921, 190, 145, 30, "Limiter", "limiter", 0, a.settings.P.Limiter, orange)
	a.button(dc, 1080, 190, 165, 30, "Reset processing", "reset", 0, false, blue)
	a.box(dc, 12, 245, 400, 194, "04  •  RECORD TRANSPORT")
	recLabel := "●  REC"
	if s.WaitingForSound {
		recLabel = "×  CANCEL"
	}
	a.button(dc, 27, 284, 90, 43, recLabel, "record", 0, s.Recording || s.WaitingForSound, red)
	autoLabel := "☐  ON SOUND"
	if a.settings.RecordOnSound {
		autoLabel = "☑  ON SOUND"
	}
	a.button(dc, 122, 284, 110, 43, autoLabel, "recordOnSound", 0, a.settings.RecordOnSound, green)
	a.button(dc, 237, 284, 75, 43, "Ⅱ", "pause", 0, s.Paused, orange)
	a.button(dc, 317, 284, 75, 43, "■", "stop", 0, false, red)
	state := "READY"
	sc := green
	if !s.Active {
		state = "NO CAPTURE"
		sc = muted
	}
	if s.WaitingForSound {
		state = "WAITING FOR SOUND"
		sc = blue
	}
	if s.Recording {
		state = "RECORDING"
		sc = red
	}
	if s.Paused {
		state = "PAUSED"
		sc = orange
	}
	surface(dc, 27, 333, 370, 66, 8, rgb(14, 21, 33), black, blendColor(sc, edge, .60))
	a.text(dc, 28, 334, 368, 22, "● "+a.tr(state), sc, 14, true, 1)
	secs := int64(0)
	if s.Rate > 0 {
		secs = s.Frames / int64(s.Rate)
	}
	timerText := fmt.Sprintf("%02d:%02d:%02d", secs/3600, secs/60%60, secs%60)
	if s.WaitingForSound {
		timerText = a.tr("WAITING...")
	}
	a.text(dc, 28, 354, 368, 43, timerText, white, 37, true, 1)
	file := a.tr("No recording yet")
	if s.Path != "" {
		file = filepath.Base(s.Path)
	}
	a.text(dc, 28, 401, 260, 23, file, muted, 13, false, 0)
	a.text(dc, 290, 401, 105, 23, fmtBytes(s.Bytes), white, 13, true, 2)
	if a.settings.RecordOnSound {
		a.text(dc, 28, 420, 368, 16, a.tr("AUTO START  •  −45 dBFS  •  500 ms PRE-ROLL"), blue, 10, true, 1)
	} else {
		a.text(dc, 28, 420, 368, 16, a.tr("MANUAL RECORDING"), muted, 10, true, 1)
	}
	a.box(dc, 12, 450, 400, 267, "05  •  RECORDINGS")
	a.text(dc, 300, 460, 95, 24, fmt.Sprintf(a.tr("%d files"), len(a.history)), muted, 12, false, 2)
	a.label(dc, 27, 488, 160, "FILE")
	a.label(dc, 185, 488, 67, "SIZE")
	a.text(dc, 254, 488, 142, 20, a.tr("PLAY / STOP / NAME / CUT"), muted, 10, true, 1)
	playing, playStatus := a.playback.snapshot()
	a.paintedHistory = a.history
	if len(a.history) == 0 {
		a.text(dc, 35, 553, 350, 28, a.tr("NO RECORDINGS YET"), muted, 15, true, 1)
		a.text(dc, 35, 583, 350, 24, a.tr("Your WAV files will appear here"), muted, 12, false, 1)
	}
	for j := 0; j < 7 && j+a.historyStart < len(a.history); j++ {
		i := j + a.historyStart
		f := a.history[i]
		y := 513 + j*23
		if f.Path == playing {
			round(dc, 26, y, 371, 22, 5, rgb(16, 54, 76), blue)
			fill(dc, 27, y+2, 3, 18, blue)
		} else if i == a.selected {
			round(dc, 26, y, 371, 22, 5, rgb(18, 55, 43), rgb(39, 112, 81))
		} else if j%2 == 0 {
			fill(dc, 26, y, 371, 22, black)
		}
		a.text(dc, 31, y, 150, 22, f.Name, white, 12, false, 0)
		a.text(dc, 184, y, 65, 22, fmtBytes(f.Size), muted, 11, false, 2)
		a.hit(26, y, 371, 22, "history", i)
		a.button(dc, 254, y, 32, 22, "▶", "rowPlay", i, f.Path == playing, blue)
		a.button(dc, 290, y, 32, 22, "■", "rowStop", i, false, red)
		a.button(dc, 326, y, 32, 22, "✎", "rowRename", i, false, orange)
		a.button(dc, 362, y, 32, 22, "✂", "rowTrim", i, false, pink)
	}
	a.button(dc, 27, 681, 125, 25, "Open folder", "openFolder", 0, false, blue)
	a.button(dc, 158, 681, 90, 25, "■ Stop", "playStop", 0, false, red)
	a.button(dc, 255, 681, 67, 25, "▲", "up", 0, false, blue)
	a.button(dc, 329, 681, 67, 25, "▼", "down", 0, false, blue)

	a.box(dc, 423, 245, 845, 286, "06  •  SPECTRUM / EQ")
	a.text(dc, 870, 255, 380, 24, a.tr("LIVE FFT  •  20 Hz – 20 kHz"), blue, 13, true, 2)
	x0, y0, gw, gh := 477, 287, 727, 208
	surface(dc, x0-2, y0-2, gw+4, gh+4, 5, rgb(12, 21, 35), black, edge)
	gradient(dc, x0, y0, gw, gh, rgb(13, 21, 35), rgb(8, 13, 23))
	for i := 0; i <= 6; i++ {
		y := y0 + i*gh/6
		line(dc, x0, y, x0+gw, y, grid, 1)
		a.text(dc, 430, y-9, 43, 18, fmt.Sprintf("%d", -i*12), muted, 11, false, 2)
		a.text(dc, x0+gw+6, y-9, 51, 18, fmt.Sprintf("%+d", 18-i*6), pink, 11, false, 0)
	}
	for _, f := range []float64{20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 20000} {
		x := x0 + int(math.Log10(f/20)/3*float64(gw))
		line(dc, x, y0, x, y0+gh, grid, 1)
		t := fmt.Sprintf("%.0f", f)
		if f >= 1000 {
			t = fmt.Sprintf("%.0fk", f/1000)
		}
		a.text(dc, x-20, y0+gh+3, 40, 18, t, muted, 11, false, 1)
	}
	step := float64(gw) / bands
	for i, v := range s.Spectrum {
		if !s.Active {
			v = -120
		}
		fraction := math.Max(0, math.Min(1, (v+72)/72))
		n := int(fraction * float64(gh) / 5)
		if n > 0 {
			xx := x0 + int(float64(i)*step) + 1
			ww := max(1, int(step)-2)
			c := blendColor(rgb(70, 80, 251), rgb(38, 223, 255), float64(i)/float64(bands-1))
			gradient(dc, xx, y0+gh-n*5, ww, n*5, c, blendColor(c, black, .78))
			fill(dc, xx, y0+gh-n*5, ww, 2, blendColor(c, white, .30))
		}
	}
	for j := 1; j < gh/5; j++ {
		y := y0 + gh - j*5
		line(dc, x0, y, x0+gw, y, rgb(10, 16, 27), 1)
	}
	rate := s.Rate
	if rate < 8000 {
		rate = 48000
	}
	curve := make([]Point, 0, 161)
	for i := 0; i <= 160; i++ {
		f := 20 * math.Pow(1000, float64(i)/160)
		db := response(rate, a.settings.P, f)
		y := y0 + gh/2 - int(db*float64(gh)/36)
		y = max(y0, min(y0+gh, y))
		x := x0 + i*gw/160
		curve = append(curve, Point{int32(x), int32(y)})
	}
	polyline(dc, curve, rgb(89, 33, 98), 5)
	polyline(dc, curve, pink, 2)
	for _, f := range frequencies {
		x := x0 + int(math.Log10(f/20)/3*float64(gw))
		y := y0 + gh/2 - int(response(rate, a.settings.P, f)*float64(gh)/36)
		circle(dc, x, max(y0, min(y0+gh, y)), 7, rgb(83, 31, 92), pink)
		circle(dc, x, max(y0, min(y0+gh, y)), 4, white, pink)
	}
	a.text(dc, 660, 255, 160, 24, "FFT dBFS  /  EQ dB", muted, 11, true, 1)
	a.text(dc, 1210, 503, 50, 20, "EQ dB", pink, 11, true, 0)
	a.box(dc, 423, 542, 463, 175, "07  •  EQUALIZER / PRESETS")
	for i, n := range []string{"Flat", "Vocal", "Music"} {
		presets := [3][4]float64{{}, {-2, -2, 3, 1}, {3, -1, 1, 2}}
		a.button(dc, 438, 581+i*34, 91, 28, n, "preset", i, a.settings.P.EQ == presets[i], pink)
	}
	for i, n := range []string{"100 Hz", "400 Hz", "2 kHz", "8.5 kHz"} {
		a.knob(dc, 567+i*86, 633, 34, a.settings.P.EQ[i], -12, 12, n, "eq", i, pink)
	}
	a.box(dc, 897, 542, 371, 175, "08  •  MONITOR / STORAGE")
	a.selectBox(dc, 912, 581, 341, 26, a.deviceName(a.settings.Output, s.Devices), "output")
	a.button(dc, 912, 612, 126, 30, "Monitor", "monitor", 0, a.settings.P.Monitor, orange)
	a.slider(dc, 1052, 612, 191, a.settings.P.Volume, -60, 0, "volume", orange)
	a.text(dc, 1045, 639, 207, 16, fmt.Sprintf(a.tr("Monitor volume  %+.0f dB"), a.settings.P.Volume), muted, 11, false, 2)
	a.selectBox(dc, 912, 663, 260, 27, a.settings.Folder, "folder")
	a.button(dc, 1180, 663, 73, 27, "Folder", "folder", 0, false, blue)
	a.text(dc, 912, 692, 341, 17, a.locale.status(s.MonitorStatus), muted, 11, false, 0)
	gradient(dc, 0, 727, W, 33, rgb(28, 36, 51), rgb(12, 17, 26))
	line(dc, 12, 727, 1268, 727, edge, 1)
	st := s.Status
	if playStatus != "" && !s.Recording && !s.WaitingForSound {
		st = playStatus
	}
	if a.notice != "" {
		st = a.notice
	}
	st = a.locale.status(st)
	if s.Discontinuities > 0 {
		st += fmt.Sprintf(a.tr("  |  discontinuities: %d"), s.Discontinuities)
	}
	circle(dc, 21, 743, 4, sigColor, sigColor)
	a.text(dc, footerStatusX, 733, footerStatusW, 20, st, white, 12, false, 0)
	a.paintCopyright(dc)
	a.text(dc, footerVersionX, 733, footerVersionW, 20, "AYA RECORDER  v"+appVersion, muted, 12, true, 2)
}
func (a *App) paintCopyright(dc uintptr) {
	c := blue
	if a.hovered(footerBrandX, 731, footerBrandW, 25) {
		c = white
		line(dc, footerBrandX+28, 753, footerBrandX+footerBrandW-28, 753, blue, 1)
	}
	a.text(dc, footerBrandX, 733, footerBrandW, 20, copyrightText, c, 13, true, 1)
	a.hit(footerBrandX, 731, footerBrandW, 25, "copyrightLink", 0)
}
func (a *App) menu(items []string) int {
	if len(items) == 0 {
		return -1
	}
	m := u("CreatePopupMenu")
	defer u("DestroyMenu", m)
	for i, s := range items {
		p := wide(s)
		u("AppendMenuW", m, 0, uintptr(i+1), uintptr(unsafe.Pointer(p)))
		runtime.KeepAlive(p)
	}
	var p Point
	u("GetCursorPos", uintptr(unsafe.Pointer(&p)))
	id := u("TrackPopupMenu", m, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, a.hwnd, 0)
	return int(id) - 1
}
func (a *App) folder() {
	buf := make([]uint16, 32768)
	title := wide(a.tr("Select recording folder"))
	bi := Browse{Owner: a.hwnd, Display: &buf[0], Title: title, Flags: 0x41}
	pid := sh("SHBrowseForFolderW", uintptr(unsafe.Pointer(&bi)))
	if pid != 0 {
		defer coFree.Call(pid)
		if sh("SHGetPathFromIDListW", pid, uintptr(unsafe.Pointer(&buf[0]))) != 0 {
			a.settings.Folder = syscall.UTF16ToString(buf)
			a.selected = -1
			a.historyStart = 0
			a.save()
			a.scan()
		}
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(title)
}
func (a *App) shellOpen(path string) {
	if path == "" {
		return
	}
	verb := wide("open")
	p := wide(path)
	r := sh("ShellExecuteW", a.hwnd, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(p)), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(p)
	if r <= 32 {
		a.notice = fmt.Sprintf("Windows could not open file (%d)", r)
	}
}
func (a *App) chooseSource(d Device) {
	if a.settings.Source != d.ID {
		a.settings.Pair = 0
	}
	a.settings.Source = d.ID
	a.pendingSource = true
	a.pendingVersion = a.engine.snapshot().SourceVersion
	a.save()
	a.send(Command{Kind: "source", Device: d, Pair: a.settings.Pair})
}
func (a *App) click(x, y int) {
	if a.editor != nil {
		a.editorClick(x, y)
		return
	}
	s := a.engine.snapshot()
	if a.pendingRecord && s.RecordVersion != a.pendingRecordVersion {
		a.pendingRecord = false
	}
	a.notice = ""
	for i := len(a.hits) - 1; i >= 0; i-- {
		h := a.hits[i]
		if x < int(h.R.L) || x >= int(h.R.R) || y < int(h.R.T) || y >= int(h.R.B) {
			continue
		}
		switch h.ID {
		case "copyrightLink":
			a.shellOpen(copyrightURL)
		case "vstList":
			a.pluginMenu(s)
		case "vstFolder":
			if !s.Recording && !s.WaitingForSound && !a.pendingRecord {
				a.addPluginFolder()
			}
		case "vstRack":
			if !s.Recording && !s.WaitingForSound && !a.pendingRecord {
				a.vstPage = true
			}
		case "vstBack":
			a.vstPage = false
		case "fxSelect":
			a.fxSend(Command{Kind: "fxParams", FXID: h.Index}, s)
		case "fxBypass", "fxRemove", "fxUp":
			a.fxSend(Command{Kind: h.ID, FXID: h.Index}, s)
		case "fxPage":
			start := s.FXParamStart + h.Index*8
			if start >= 0 && start < s.FXParamTotal {
				a.fxSend(Command{Kind: "fxParams", FXID: s.FXSelected, FXParamStart: start}, s)
			}
		case "fxDelta", "fxValue":
			i := h.Index
			if h.ID == "fxDelta" {
				i /= 4
			}
			if i < 0 || i >= len(s.FXParams) {
				break
			}
			p := s.FXParams[i]
			value := p.Value
			if h.ID == "fxDelta" {
				value += []float32{-.1, -.01, .01, .1}[h.Index%4]
			} else {
				var opts []string
				for j := 0; j <= 20; j++ {
					opts = append(opts, fmt.Sprintf("%d%%", j*5))
				}
				j := a.menu(opts)
				if j < 0 {
					break
				}
				value = float32(j) / 20
			}
			a.fxSend(Command{Kind: "fxSet", FXID: s.FXSelected, FXParamStart: s.FXParamStart, FXParamIndex: p.Index, FXValue: max(0, min(1, value))}, s)
		case "editorOpen":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.notice = "Stop recording / waiting before editing"
				break
			}
			if len(a.history) == 0 {
				a.notice = "No recordings to edit"
				break
			}
			if a.selected < 0 || a.selected >= len(a.history) {
				var names []string
				for _, f := range a.history {
					names = append(names, f.Name)
				}
				i := a.menu(names)
				if i < 0 || i >= len(a.history) {
					break
				}
				a.selected = i
			}
			a.openEditor(a.history[a.selected].Path)
		case "settingsOpen":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.notice = "Stop recording / waiting before changing settings"
				break
			}
			a.settingsPage = true
		case "settingsBack":
			a.settingsPage = false
		case "language":
			if h.Index >= 0 && h.Index < len(languages) {
				a.setLanguage(languages[h.Index].Code)
				a.save()
			}
		case "languageFiles":
			if err := seedLocales(a.langDir()); err != nil {
				a.notice = err.Error()
			} else {
				a.shellOpen(a.langDir())
			}
		case "languageReload":
			a.setLanguage(a.settings.Language)
			a.notice = "Translations reloaded"
		case "refresh":
			a.send(Command{Kind: "refresh"})
		case "source":
			if s.Recording || s.WaitingForSound || a.pendingRecord || a.pendingSource {
				break
			}
			var labels []string
			for _, d := range s.Devices {
				p := "INPUT  /  "
				if d.Loop {
					p = "OUTPUT /  "
				}
				labels = append(labels, a.tr(p)+d.Name)
			}
			i := a.menu(labels)
			if i >= 0 && i < len(s.Devices) {
				a.chooseSource(s.Devices[i])
			}
		case "quickFormat":
			if !s.Recording && !s.WaitingForSound && !a.pendingRecord {
				a.settings.Bits = h.Index
				a.save()
			} else {
				a.notice = "Stop recording / waiting before changing format"
			}
		case "pair":
			if s.Recording || s.WaitingForSound || a.pendingRecord || s.Channels < 2 {
				break
			}
			var list []string
			for i := 0; i+1 < s.Channels; i += 2 {
				list = append(list, fmt.Sprintf("%d / %d", i+1, i+2))
			}
			i := a.menu(list)
			if i >= 0 {
				a.settings.Pair = i * 2
				a.send(Command{Kind: "pair", Pair: i * 2})
				a.save()
			}
		case "record":
			if s.WaitingForSound {
				a.send(Command{Kind: "stop"})
			} else if s.Active && !s.Recording && !a.pendingSource && !a.pendingRecord && !a.fxPending {
				a.playback.stop()
				a.pendingRecordVersion = s.RecordVersion
				a.pendingRecord = a.send(Command{Kind: "record", Folder: a.settings.Folder, Bits: a.settings.Bits, WaitForSound: a.settings.RecordOnSound})
			}
		case "recordOnSound":
			if !s.Recording && !s.WaitingForSound && !a.pendingRecord {
				a.settings.RecordOnSound = !a.settings.RecordOnSound
				a.save()
			}
		case "pause":
			if s.Recording {
				a.send(Command{Kind: "pause"})
			}
		case "stop":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.send(Command{Kind: "stop"})
			}
		case "folder":
			if !s.Recording && !s.WaitingForSound && !a.pendingRecord {
				a.playback.stop()
				a.folder()
			}
		case "openFolder":
			if err := os.MkdirAll(a.settings.Folder, 0755); err == nil {
				a.shellOpen(a.settings.Folder)
			} else {
				a.notice = err.Error()
			}
		case "history":
			if h.Index >= 0 && h.Index < len(a.paintedHistory) {
				a.selectPath(a.paintedHistory[h.Index].Path)
			}
		case "rowPlay":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.notice = "Stop recording / waiting before playback (avoids recapturing audio)"
				break
			}
			if h.Index >= 0 && h.Index < len(a.paintedHistory) {
				a.selectPath(a.paintedHistory[h.Index].Path)
				a.playback.start(a.paintedHistory[h.Index].Path, a.settings.Output)
			}
		case "rowStop":
			if h.Index >= 0 && h.Index < len(a.paintedHistory) {
				playing, _ := a.playback.snapshot()
				if playing == a.paintedHistory[h.Index].Path {
					a.playback.stop()
				}
			}
		case "playStop":
			a.playback.stop()
		case "rowTrim":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.notice = "Stop recording / waiting before editing"
				break
			}
			if h.Index >= 0 && h.Index < len(a.paintedHistory) {
				a.openEditor(a.paintedHistory[h.Index].Path)
			}
		case "rowRename":
			if s.Recording || s.WaitingForSound || a.pendingRecord {
				a.notice = "Stop recording / waiting before renaming"
				break
			}
			if h.Index >= 0 && h.Index < len(a.paintedHistory) {
				path := a.paintedHistory[h.Index].Path
				playing, _ := a.playback.snapshot()
				if playing == path {
					a.playback.stop()
				}
				name, ok := renameDialog(a.hwnd, path)
				if ok {
					target, err := renameFile(path, name)
					if err != nil {
						a.notice = err.Error()
					} else {
						a.scan()
						for i, f := range a.history {
							if f.Path == target {
								a.selected = i
								a.historyStart = min(i, max(0, len(a.history)-7))
								break
							}
						}
						a.notice = "Renamed: " + filepath.Base(target)
					}
				}
			}
		case "up":
			a.historyStart = max(0, a.historyStart-7)
		case "down":
			a.historyStart = min(max(0, len(a.history)-7), a.historyStart+7)
		case "limiter":
			a.settings.P.Limiter = !a.settings.P.Limiter
			a.params()
			a.save()
		case "reset":
			a.settings.P.Gain = 0
			a.settings.P.EQ = [4]float64{}
			a.settings.P.Balance = 0
			a.settings.P.Limiter = false
			a.params()
			a.save()
		case "preset":
			switch h.Index {
			case 0:
				a.settings.P.EQ = [4]float64{}
			case 1:
				a.settings.P.EQ = [4]float64{-2, -2, 3, 1}
			case 2:
				a.settings.P.EQ = [4]float64{3, -1, 1, 2}
			}
			a.params()
			a.save()
		case "output":
			var ds []Device
			var labels []string
			for _, d := range s.Devices {
				if d.Loop {
					ds = append(ds, d)
					labels = append(labels, d.Name)
				}
			}
			i := a.menu(labels)
			if i >= 0 && i < len(ds) {
				a.playback.stop()
				a.settings.Output = ds[i].ID
				a.send(Command{Kind: "output", Output: a.settings.Output})
				a.save()
			}
		case "monitor":
			a.settings.P.Monitor = !a.settings.P.Monitor
			a.params()
			a.save()
		case "gain", "volume", "eq", "balance", "settingsVolume":
			a.drag = h.ID
			a.dragIndex = h.Index
			u("SetCapture", a.hwnd)
			a.move(x, y)
		}
		break
	}
	u("InvalidateRect", a.hwnd, 0, 0)
}
func (a *App) move(x, y int) {
	if a.editor != nil {
		a.editorMove(x)
		return
	}
	if a.drag == "" {
		return
	}
	switch a.drag {
	case "gain":
		a.settings.P.Gain = math.Round(math.Max(-24, math.Min(24, float64(x-922)/320*48-24))*10) / 10
	case "balance":
		a.settings.P.Balance = math.Round(math.Max(-1, math.Min(1, float64(x-1042)/200*2-1))*100) / 100
	case "settingsVolume":
		a.settings.P.Volume = math.Round(math.Max(-60, math.Min(0, float64(x-340)/400*60-60)))
	case "volume":
		a.settings.P.Volume = math.Round(math.Max(-60, math.Min(0, float64(x-1052)/191*60-60)))
	case "eq":
		cx := 567 + a.dragIndex*86
		cy := 633
		angle := math.Atan2(float64(y-cy), float64(x-cx)) * 180 / math.Pi
		if angle < 135 {
			angle += 360
		}
		angle = math.Max(135, math.Min(405, angle))
		a.settings.P.EQ[a.dragIndex] = math.Round(((angle-135)/270*24-12)*10) / 10
	}
	a.params()
	u("InvalidateRect", a.hwnd, 0, 0)
}
func (a *App) tick() {
	a.editorTick()
	s := a.engine.snapshot()
	a.vstTick(s)
	if a.pendingRecord && s.RecordVersion != a.pendingRecordVersion {
		a.pendingRecord = false
	}
	if !a.sourceSet && len(s.Devices) > 0 {
		a.sourceSet = true
		d := s.Devices[0]
		for _, v := range s.Devices {
			if v.ID == a.settings.Source {
				d = v
				break
			}
		}
		a.chooseSource(d)
		if a.settings.Output == "" {
			for _, v := range s.Devices {
				if v.Loop {
					a.settings.Output = v.ID
					break
				}
			}
		}
		a.send(Command{Kind: "output", Output: a.settings.Output})
		a.params()
		a.save()
	}
	if a.pendingSource && s.SourceVersion != a.pendingVersion {
		a.pendingSource = false
	}
	if !s.Recording && s.Path != a.lastSaved {
		a.lastSaved = s.Path
		a.scan()
	}
	if time.Since(a.lastScan) > 5*time.Second && !s.Recording {
		a.scan()
	}
	u("InvalidateRect", a.hwnd, 0, 0)
}
func xy(l uintptr) (int, int) { return int(int16(l & 0xffff)), int(int16((l >> 16) & 0xffff)) }
func wnd(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	if app == nil {
		return u("DefWindowProcW", hwnd, uintptr(msg), wp, lp)
	}
	a := app
	switch msg {
	case 0x0005:
		var r Rect
		u("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
		a.w = max(1, int(r.R))
		a.h = max(1, int(r.B))
		return 0
	case 0x0014:
		return 1
	case 0x000f:
		var ps Paint
		dc := u("BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
		if dc != 0 {
			w, h := max(1, a.w), max(1, a.h)
			mem := g("CreateCompatibleDC", dc)
			bmp := g("CreateCompatibleBitmap", dc, uintptr(w), uintptr(h))
			old := g("SelectObject", mem, bmp)
			g("SetMapMode", mem, 8)
			g("SetWindowExtEx", mem, W, H, 0)
			g("SetViewportExtEx", mem, uintptr(w), uintptr(h), 0)
			a.paint(mem, a.engine.snapshot())
			g("SetMapMode", mem, 1)
			g("BitBlt", dc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, 0xcc0020)
			g("SelectObject", mem, old)
			g("DeleteObject", bmp)
			g("DeleteDC", mem)
		}
		u("EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x0113:
		a.tick()
		return 0
	case 0x020a: // Mouse wheel: zoom in the editor.
		if a.editor != nil && a.editor.advanced != nil && !a.editor.saving {
			d := int16(wp >> 16)
			if d != 0 {
				idx := 1
				if d < 0 {
					idx = -1
				}
				a.advancedAction(a.editor, "azoom", idx, 0)
				u("InvalidateRect", a.hwnd, 0, 0)
			}
			return 0
		}
	case 0x0100: // Editor keyboard shortcuts.
		if a.editor != nil && a.editor.advanced != nil && !a.editor.saving {
			ctrl := u("GetKeyState", 0x11)&0x8000 != 0
			id := ""
			if ctrl {
				switch wp {
				case 'C':
					id = "acopy"
				case 'X':
					id = "acut"
				case 'V':
					id = "apaste"
				case 'Z':
					id = "aundo"
				case 'A':
					id = "aall"
				case 'S':
					id = "asave"
				}
			} else if isEditorDeleteKey(wp) {
				id = "adelete"
			} else if wp == 0x20 {
				p, _ := a.playback.snapshot()
				if p == a.editor.path {
					id = "astop"
				} else {
					id = "aplay"
				}
			}
			if id != "" {
				a.advancedAction(a.editor, id, 0, 0)
				u("InvalidateRect", a.hwnd, 0, 0)
				return 0
			}
		}
	case 0x0201:
		x, y := xy(lp)
		a.click(x*W/max(1, a.w), y*H/max(1, a.h))
		return 0
	case 0x02a3: // WM_MOUSELEAVE
		a.hoverX, a.hoverY = -1, -1
		a.trackingMouse = false
		return 0
	case 0x0200:
		if !a.trackingMouse {
			info := struct {
				Size, Flags uint32
				Hwnd        uintptr
				HoverTime   uint32
			}{Flags: 2, Hwnd: hwnd}
			info.Size = uint32(unsafe.Sizeof(info))
			a.trackingMouse = u("TrackMouseEvent", uintptr(unsafe.Pointer(&info))) != 0
		}
		x, y := xy(lp)
		a.hoverX, a.hoverY = x*W/max(1, a.w), y*H/max(1, a.h)
		if a.drag != "" {
			a.move(a.hoverX, a.hoverY)
		}
		return 0
	case 0x0202:
		if a.drag != "" {
			a.drag = ""
			u("ReleaseCapture")
			a.save()
		}
		return 0
	case 0x0215:
		a.drag = ""
		return 0
	case 0x0010:
		if a.editor != nil {
			if a.editor.saving {
				a.editor.notice = "Finish saving before closing"
				return 0
			}
			if !a.confirmEditClose() {
				return 0
			}
			a.closeEditor()
		}
		u("KillTimer", hwnd, 1)
		a.playback.stop()
		a.save()
		a.send(Command{Kind: "quit"})
		select {
		case <-a.engine.done:
		case <-time.After(5 * time.Second):
		}
		u("DestroyWindow", hwnd)
		return 0
	case 0x0002:
		u("PostQuitMessage", 0)
		return 0
	}
	return u("DefWindowProcW", hwnd, uintptr(msg), wp, lp)
}
func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u("SetProcessDPIAware")
	r, _, _ := coInit.Call(0, 2)
	if !fail(r) {
		defer coUninit.Call()
	}
	s, cfg := defaultSettings()
	a := &App{engine: newEngine(), settings: s, config: cfg, selected: -1, fonts: map[int]uintptr{}, w: W, h: H, hoverX: -1, hoverY: -1}
	app = a
	a.setLanguage(s.Language)
	if err := seedLocales(a.langDir()); err != nil {
		a.notice = err.Error()
	}
	a.setLanguage(s.Language)
	a.scan()
	if len(a.settings.VSTFolders) > 0 {
		a.scanPlugins()
	}
	hinst := k("GetModuleHandleW", 0)
	cl := wide("AYARecorderNativeV036")
	title := wide("AYA Recorder v" + appVersion)
	wc := WndClass{Size: uint32(unsafe.Sizeof(WndClass{})), Style: 3, Proc: syscall.NewCallback(wnd), Instance: hinst, Cursor: u("LoadCursorW", 0, 32512), Icon: u("LoadIconW", 0, 32512), ClassName: cl}
	if u("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return
	}
	sw := int(u("GetSystemMetrics", 0))
	shh := int(u("GetSystemMetrics", 1))
	ww := min(1310, max(900, sw-50))
	hh := min(820, max(600, shh-70))
	hwnd := u("CreateWindowExW", 0, uintptr(unsafe.Pointer(cl)), uintptr(unsafe.Pointer(title)), 0x00cf0000, uintptr(max(0, (sw-ww)/2)), uintptr(max(0, (shh-hh)/2)), uintptr(ww), uintptr(hh), 0, 0, hinst, 0)
	runtime.KeepAlive(cl)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return
	}
	a.hwnd = hwnd
	// Best-effort native dark caption on supported Windows builds.
	if p := dwm.NewProc("DwmSetWindowAttribute"); p.Find() == nil {
		enabled := int32(1)
		r, _, _ := p.Call(hwnd, 20, uintptr(unsafe.Pointer(&enabled)), 4)
		if int32(r) < 0 {
			p.Call(hwnd, 19, uintptr(unsafe.Pointer(&enabled)), 4)
		}
		runtime.KeepAlive(enabled)
	}
	u("ShowWindow", hwnd, 5)
	u("UpdateWindow", hwnd)
	u("SetTimer", hwnd, 1, 50, 0)
	var m Message
	for {
		r := int32(u("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if r <= 0 {
			break
		}
		u("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		u("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	for _, f := range a.fonts {
		g("DeleteObject", f)
	}
}
