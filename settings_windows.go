package main

import (
	"fmt"
	"path/filepath"
)

func (a *App) tr(s string) string { return a.locale.tr(s) }
func (a *App) langDir() string    { return filepath.Join(filepath.Dir(a.config), "lang") }
func (a *App) setLanguage(code string) {
	a.settings.Language = validLanguage(code)
	a.locale = loadLocale(a.settings.Language, a.langDir())
}
func (a *App) paintSettings(dc uintptr, s Snapshot) {
	a.hits = nil
	gradient(dc, 0, 0, W, H, rgb(17, 22, 34), bg)
	gradient(dc, 0, 0, W, 60, rgb(31, 40, 58), rgb(12, 17, 26))
	a.text(dc, 22, 5, 700, 48, "AYA Recorder  /  "+a.tr("SETTINGS"), white, 26, true, 0)
	a.button(dc, 1040, 10, 218, 40, "← Record studio", "settingsBack", 0, true, blue)
	a.box(dc, 12, 72, 1256, 166, "01  •  LANGUAGE / INTERFACE")
	a.label(dc, 30, 113, 400, "Language")
	for i, l := range languages {
		a.button(dc, 30+i*174, 140, 165, 40, l.Name, "language", i, a.settings.Language == l.Code, blue)
	}
	a.button(dc, 30, 189, 240, 34, "Language files", "languageFiles", 0, false, blue)
	a.button(dc, 280, 189, 250, 34, "Reload translations", "languageReload", 0, false, blue)
	a.text(dc, 545, 189, 690, 34, a.langDir(), muted, 13, false, 0)
	a.box(dc, 12, 250, 620, 242, "02  •  AUDIO DEVICES")
	a.label(dc, 30, 291, 580, "CAPTURE DEVICE  •  INPUT OR OUTPUT")
	name := a.deviceName(a.settings.Source, s.Devices)
	for _, d := range s.Devices {
		if d.ID == a.settings.Source && d.Loop {
			name = a.tr("OUTPUT / ") + name
		}
	}
	a.selectBox(dc, 30, 314, 580, 35, name, "source")
	a.label(dc, 30, 358, 580, "Playback / monitor device")
	a.selectBox(dc, 30, 380, 580, 35, a.deviceName(a.settings.Output, s.Devices), "output")
	a.label(dc, 30, 428, 105, "CHANNELS")
	pair := fmt.Sprintf("%d / %d", a.settings.Pair+1, a.settings.Pair+2)
	if s.Channels == 1 {
		pair = a.tr("Mono ×2")
	}
	a.selectBox(dc, 140, 424, 110, 35, pair, "pair")
	a.button(dc, 340, 424, 270, 35, "Refresh devices", "refresh", 0, false, blue)
	a.box(dc, 644, 250, 624, 242, "03  •  RECORDING / STORAGE")
	a.label(dc, 662, 291, 580, "Recording folder")
	a.selectBox(dc, 662, 314, 440, 35, a.settings.Folder, "folder")
	a.button(dc, 1110, 314, 140, 35, "Folder", "folder", 0, false, blue)
	a.label(dc, 662, 358, 240, "WAV FORMAT / BIT")
	a.label(dc, 1090, 358, 160, "SAMPLE RATE")
	for i, b := range []int{16, 24, 32} {
		l := fmt.Sprint(b) + " PCM"
		if b == 32 {
			l = "32 FLOAT"
		}
		a.button(dc, 662+i*130, 380, 120, 35, l, "quickFormat", b, a.settings.Bits == b, blue)
	}
	a.text(dc, 1090, 380, 160, 35, fmt.Sprintf("%d Hz", s.Rate), blue, 18, true, 1)
	l := "☐  ON SOUND"
	if a.settings.RecordOnSound {
		l = "☑  ON SOUND"
	}
	a.button(dc, 662, 424, 200, 35, l, "recordOnSound", 0, a.settings.RecordOnSound, green)
	a.button(dc, 1000, 424, 250, 35, "Open folder", "openFolder", 0, false, blue)
	a.box(dc, 12, 504, 1256, 212, "04  •  MONITOR / PROCESSING")
	a.button(dc, 30, 554, 200, 38, "Monitor", "monitor", 0, a.settings.P.Monitor, orange)
	a.button(dc, 242, 554, 200, 38, "Limiter", "limiter", 0, a.settings.P.Limiter, orange)
	a.button(dc, 454, 554, 250, 38, "Reset processing", "reset", 0, false, blue)
	a.text(dc, 30, 604, 300, 29, fmt.Sprintf(a.tr("Monitor volume  %+.0f dB"), a.settings.P.Volume), white, 16, true, 0)
	a.slider(dc, 340, 600, 400, a.settings.P.Volume, -60, 0, "settingsVolume", orange)
	a.text(dc, 30, 665, 1190, 25, a.locale.status(s.MonitorStatus), muted, 14, false, 0)
	msg := a.notice
	if msg == "" {
		msg = "Settings saved automatically"
	}
	a.text(dc, 22, 728, 700, 25, a.locale.status(msg), white, 14, false, 0)
	a.paintCopyright(dc)
	a.text(dc, footerVersionX, 733, footerVersionW, 20, "AYA RECORDER  v"+appVersion, muted, 12, true, 2)
}
