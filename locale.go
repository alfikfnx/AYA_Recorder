package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

//go:embed lang/*.json
var localeFiles embed.FS
var languages = []struct{ Code, Name string }{{"en", "English"}, {"ru", "Русский"}, {"de", "Deutsch"}, {"zh", "简体中文"}, {"fr", "Français"}, {"es", "Español"}, {"it", "Italiano"}}

type locale map[string]string

func validLanguage(code string) string {
	for _, l := range languages {
		if l.Code == code {
			return code
		}
	}
	return "en"
}
func loadLocale(code, dir string) locale {
	code = validLanguage(code)
	m := locale{}
	b, _ := localeFiles.ReadFile("lang/" + code + ".json")
	_ = json.Unmarshal(b, &m)
	if dir != "" {
		if b, e := os.ReadFile(filepath.Join(dir, code+".json")); e == nil {
			var overrides locale
			if json.Unmarshal(b, &overrides) == nil {
				for k, v := range overrides {
					if v != "" {
						m[k] = v
					}
				}
			}
		}
	}
	return m
}
func (m locale) tr(s string) string {
	if v := m[s]; v != "" {
		return v
	}
	return s
}
func (m locale) status(s string) string {
	if v := m[s]; v != "" {
		return v
	}
	for _, p := range []string{"Capture ready: ", "Waiting for sound: ", "Playing: ", "Playback: ", "Renamed: "} {
		if strings.HasPrefix(s, p) {
			return m.tr(p) + strings.TrimPrefix(s, p)
		}
	}
	return s
}
func seedLocales(dir string) error {
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	for _, l := range languages {
		p := filepath.Join(dir, l.Code+".json")
		f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		b, _ := localeFiles.ReadFile("lang/" + l.Code + ".json")
		_, e = f.Write(b)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
