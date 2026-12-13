package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalesComplete(t *testing.T) {
	en := loadLocale("en", "")
	for _, l := range languages {
		m := loadLocale(l.Code, "")
		if len(m) != len(en) {
			t.Fatalf("%s: %d != %d", l.Code, len(m), len(en))
		}
		for k := range en {
			if m[k] == "" {
				t.Fatalf("%s missing %s", l.Code, k)
			}
		}
	}
}
func TestLocaleOverridesAndFallback(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "ru.json"), []byte(`{"EDITOR":"МОЙ РЕДАКТОР","SETTINGS":""}`), 0600)
	m := loadLocale("ru", d)
	if m.tr("EDITOR") != "МОЙ РЕДАКТОР" || m.tr("SETTINGS") != "НАСТРОЙКИ" || m.tr("unknown") != "unknown" {
		t.Fatal(m)
	}
	if loadLocale("../../x", d).tr("EDITOR") != "EDITOR" {
		t.Fatal("fallback")
	}
}
func TestLocalizedStatusPreservesFilename(t *testing.T) {
	m := loadLocale("ru", "")
	if got := m.status("Playing: test.wav"); got != "Воспроизведение: test.wav" {
		t.Fatal(got)
	}
	if m.status("C:\\file.wav") != "C:\\file.wav" {
		t.Fatal("changed path")
	}
}

func TestLocaleSeedDoesNotOverwrite(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "ru.json")
	if e := os.WriteFile(p, []byte(`{"EDITOR":"CUSTOM"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if e := seedLocales(d); e != nil {
		t.Fatal(e)
	}
	if loadLocale("ru", d).tr("EDITOR") != "CUSTOM" {
		t.Fatal("overwrote user translation")
	}
	for _, l := range languages {
		if _, e := os.Stat(filepath.Join(d, l.Code+".json")); e != nil {
			t.Fatal(e)
		}
	}
}
