package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPHPSettingsValidate(t *testing.T) {
	if err := DefaultPHPSettings().Validate(); err != nil {
		t.Fatalf("the defaults must be valid: %v", err)
	}
	for name, change := range map[string]func(*PHPSettings){
		"memory":  func(s *PHPSettings) { s.MemoryMB = 1 },
		"upload":  func(s *PHPSettings) { s.UploadMB = 0 },
		"seconds": func(s *PHPSettings) { s.MaxSeconds = -1 },
		"vars":    func(s *PHPSettings) { s.MaxInputVars = 5 },
		"xdebug":  func(s *PHPSettings) { s.Xdebug = "on\nauto_prepend_file=x" },
	} {
		s := DefaultPHPSettings()
		change(&s)
		if s.Validate() == nil {
			t.Errorf("a bad %s was accepted", name)
		}
	}
}

func TestLoadSettingsFillsPHP(t *testing.T) {
	p := Paths{Root: t.TempDir()}
	load := func(content string) PHPSettings {
		t.Helper()
		if err := os.WriteFile(filepath.Join(p.Root, "settings.json"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := p.LoadSettings()
		if err != nil {
			t.Fatal(err)
		}
		return s.PHP
	}
	d := DefaultPHPSettings()
	if got := load(`{"http_port": 80}`); got != d {
		t.Errorf("settings of an older version: got %+v", got)
	}
	want := d
	want.MemoryMB, want.MaxSeconds = 1024, 0
	if got := load(`{"php": {"memory_mb": 1024, "max_seconds": 0}}`); got != want {
		t.Errorf("partly set: got %+v, want %+v", got, want)
	}
	if got := load(`{"php": {"memory_mb": -5}}`); got != d {
		t.Errorf("a broken value must not reach php.ini: got %+v", got)
	}
}
