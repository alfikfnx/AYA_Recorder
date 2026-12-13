package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func (a *App) scanPlugins() {
	if a.vstScan != nil {
		return
	}
	ch := make(chan []vstEntry, 1)
	a.vstScan = ch
	dirs := append([]string(nil), a.settings.VSTFolders...)
	go func() { ch <- scanVST(dirs) }()
}
func (a *App) addPluginFolder() {
	if a.vstScan != nil {
		a.notice = "Scanning VST folders"
		return
	}
	buf := make([]uint16, 32768)
	title := wide(a.tr("Select VST plugin folder"))
	bi := Browse{Owner: a.hwnd, Display: &buf[0], Title: title, Flags: 0x41}
	pid := sh("SHBrowseForFolderW", uintptr(unsafe.Pointer(&bi)))
	if pid != 0 {
		defer coFree.Call(pid)
		if sh("SHGetPathFromIDListW", pid, uintptr(unsafe.Pointer(&buf[0]))) != 0 {
			a.settings.VSTFolders = addVSTFolder(a.settings.VSTFolders, syscall.UTF16ToString(buf))
			a.save()
			a.scanPlugins()
			a.notice = "Scanning VST folders"
		}
	}
	runtime.KeepAlive(buf)
	runtime.KeepAlive(title)
}
func (a *App) fxSend(c Command, s Snapshot) {
	if a.fxPending || a.pendingRecord || a.pendingSource || s.Recording || s.WaitingForSound {
		a.notice = "Stop recording / waiting before changing VST"
		return
	}
	a.fxVersion = s.FXVersion
	a.fxPending = a.send(c)
}
func (a *App) pluginMenu(s Snapshot) {
	if a.vstScan != nil {
		a.notice = "Scanning VST folders"
		return
	}
	items := []string{a.tr("Rescan VST folders"), a.tr("Manage VST folders")}
	for _, p := range a.vstCatalog {
		label := p.Name + "  [" + p.Kind + "]  •  " + filepath.Base(filepath.Dir(p.Path))
		if !p.Loadable {
			label += "  —  " + a.tr("Not supported")
		}
		items = append(items, strings.ReplaceAll(label, "&", "&&"))
	}
	if len(a.vstCatalog) == 0 {
		items = append(items, a.tr("No VST plugins found"))
	}
	i := a.menu(items)
	switch i {
	case -1:
		return
	case 0:
		a.scanPlugins()
		a.notice = "Scanning VST folders"
		return
	case 1:
		if len(a.settings.VSTFolders) == 0 {
			a.addPluginFolder()
			return
		}
		dirs := make([]string, len(a.settings.VSTFolders))
		for j, d := range a.settings.VSTFolders {
			dirs[j] = a.tr("Remove folder") + ": " + strings.ReplaceAll(d, "&", "&&")
		}
		j := a.menu(dirs)
		if j >= 0 && j < len(dirs) {
			a.settings.VSTFolders = append(a.settings.VSTFolders[:j], a.settings.VSTFolders[j+1:]...)
			a.save()
			a.scanPlugins()
		}
		return
	}
	i -= 2
	if i < 0 || i >= len(a.vstCatalog) {
		return
	}
	p := a.vstCatalog[i]
	if !p.Loadable {
		a.notice = "VST3 hosting not supported in this version"
		return
	}
	if !s.Active {
		a.notice = "Select an active audio source first"
		return
	}
	if s.Recording || s.WaitingForSound || a.pendingRecord || a.fxPending {
		a.notice = "Stop recording / waiting before changing VST"
		return
	}
	msg := wide(a.tr("VST plugins run native code. Load only a trusted plugin.") + "\n\n" + p.Path)
	title := wide("AYA Recorder / VST")
	yes := u("MessageBoxW", a.hwnd, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x34|0x100) == 6
	runtime.KeepAlive(msg)
	runtime.KeepAlive(title)
	if yes {
		a.fxSend(Command{Kind: "fxAdd", FXPath: p.Path}, a.engine.snapshot())
		if a.fxPending {
			a.notice = "Loading VST"
		}
	}
}
func (a *App) paintVST(dc uintptr, s Snapshot) {
	a.hits = nil
	gradient(dc, 0, 0, W, H, rgb(17, 22, 34), bg)
	gradient(dc, 0, 0, W, 60, rgb(31, 40, 58), rgb(12, 17, 26))
	a.text(dc, 22, 5, 670, 48, "AYA Recorder  /  "+a.tr("VST EFFECT RACK"), white, 26, true, 0)
	a.button(dc, 760, 10, 180, 40, "VST plugins ▾", "vstList", 0, true, pink)
	a.button(dc, 950, 10, 60, 40, "+", "vstFolder", 0, true, green)
	a.button(dc, 1020, 10, 240, 40, "← Record studio", "vstBack", 0, true, blue)
	a.box(dc, 12, 72, 540, 640, "VST EFFECT RACK")
	a.text(dc, 30, 112, 505, 25, a.tr("Effects are processed from top to bottom"), muted, 13, false, 0)
	if len(s.FX) == 0 {
		a.text(dc, 30, 154, 505, 45, a.tr("Select a VST plugin from the list"), white, 18, true, 0)
	}
	for i, f := range s.FX {
		y := 148 + i*61
		surface(dc, 28, y, 508, 52, 8, rgb(33, 42, 59), panel, edge)
		a.button(dc, 35, y+7, 258, 38, fmt.Sprintf("%d  •  %s", i+1, f.Name), "fxSelect", f.ID, s.FXSelected == f.ID, pink)
		a.button(dc, 299, y+7, 108, 38, "Bypass", "fxBypass", f.ID, f.Bypass, orange)
		a.button(dc, 413, y+7, 52, 38, "↑", "fxUp", f.ID, false, blue)
		a.button(dc, 471, y+7, 57, 38, "×", "fxRemove", f.ID, false, red)
	}
	a.text(dc, 30, 660, 505, 33, fmt.Sprintf("%s: %d / 8", a.tr("VST plugins"), len(s.FX)), blue, 14, true, 0)
	a.box(dc, 564, 72, 704, 640, "VST PARAMETERS")
	a.text(dc, 582, 112, 660, 25, a.tr("Normalized parameter values (0–100%)"), muted, 13, false, 0)
	if s.FXSelected == 0 {
		a.text(dc, 582, 150, 660, 45, a.tr("Select an effect to change its parameters"), white, 18, true, 0)
	} else if s.FXParamTotal == 0 {
		a.text(dc, 582, 150, 660, 45, a.tr("No editable parameters"), white, 18, true, 0)
	}
	for i, p := range s.FXParams {
		y := 148 + i*57
		surface(dc, 580, y, 672, 50, 8, rgb(29, 37, 51), panel, edge)
		a.text(dc, 592, y+1, 255, 24, p.Name, white, 15, true, 0)
		a.text(dc, 592, y+24, 255, 22, fmt.Sprintf("%s   %.1f%%", p.Display, p.Value*100), muted, 13, false, 0)
		a.button(dc, 854, y+7, 80, 35, "−10%", "fxDelta", i*4, false, pink)
		a.button(dc, 939, y+7, 72, 35, "−1%", "fxDelta", i*4+1, false, pink)
		a.button(dc, 1016, y+7, 72, 35, "+1%", "fxDelta", i*4+2, false, pink)
		a.button(dc, 1093, y+7, 75, 35, "+10%", "fxDelta", i*4+3, false, pink)
		a.button(dc, 1173, y+7, 70, 35, "% ▾", "fxValue", i, false, blue)
	}
	if s.FXParamTotal > 0 {
		a.button(dc, 582, 644, 90, 40, "←", "fxPage", -1, false, blue)
		a.text(dc, 682, 644, 465, 40, fmt.Sprintf("%d–%d / %d", s.FXParamStart+1, min(s.FXParamStart+8, s.FXParamTotal), s.FXParamTotal), white, 16, true, 1)
		a.button(dc, 1155, 644, 90, 40, "→", "fxPage", 1, false, blue)
	}
	st := a.notice
	if st == "" {
		st = s.FXStatus
	}
	if st == "" {
		st = "VST2 x64 • 2 in / 2 out"
	}
	a.text(dc, 22, 728, 1230, 25, a.locale.status(st), white, 14, false, 0)
}
func (a *App) vstTick(s Snapshot) {
	if a.vstScan != nil {
		select {
		case list := <-a.vstScan:
			a.vstCatalog = list
			a.vstScan = nil
			a.notice = fmt.Sprintf("%s: %d", a.tr("VST plugins"), len(list))
		default:
		}
	}
	if a.fxPending && s.FXVersion != a.fxVersion {
		a.fxPending = false
		a.notice = s.FXStatus
	}
}
