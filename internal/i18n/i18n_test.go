package i18n

import (
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalesConsistent(t *testing.T) {
	c, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c[Default]; !ok {
		t.Fatalf("default locale %s is missing", Default)
	}
	ref := slices.Sorted(maps.Keys(c[Default]))
	for lang, m := range c {
		if keys := slices.Sorted(maps.Keys(m)); !slices.Equal(ref, keys) {
			t.Errorf("%s: key set differs from %s", lang, Default)
		}
		for k, v := range m {
			if v == "" {
				t.Errorf("%s: empty value for %q", lang, k)
			}
		}
	}
}

func TestLanguages(t *testing.T) {
	langs := Languages()
	if !slices.IsSorted(langs) || !slices.Contains(langs, Default) {
		t.Fatalf("languages = %v", langs)
	}
	if !Exists(Default) || Exists("xx_XX") {
		t.Fatal("Exists returns a wrong result")
	}
}

func TestT(t *testing.T) {
	if got := T("xx_XX", "menu.file"); got != T(Default, "menu.file") {
		t.Errorf("unknown language: %q", got)
	}
	if got := T(Default, "no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key: %q", got)
	}
	if T("ru_RU", "menu.file") == T(Default, "menu.file") {
		t.Error("ru_RU translation equals en_US")
	}
}

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want Lang
	}{
		{"пусто", nil, Default},
		{"LANG", map[string]string{"LANG": "ru_RU.UTF-8"}, "ru_RU"},
		{"приоритет LC_ALL", map[string]string{"LC_ALL": "en_US.UTF-8", "LANG": "ru_RU.UTF-8"}, "en_US"},
		{"неизвестная", map[string]string{"LANG": "de_DE.UTF-8"}, Default},
		{"пропуск неизвестной", map[string]string{"LC_ALL": "C", "LANG": "ru_RU"}, "ru_RU"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Detect(func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestParseLang(t *testing.T) {
	for in, want := range map[string]Lang{"ru_RU": "ru_RU", "de_de": "de_DE", "FIL_ph": "fil_PH"} {
		if got, ok := ParseLang(in); !ok || got != want {
			t.Errorf("%q: got %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "C", "de", "de-DE", "deutsch_DE", "de_DE.UTF-8"} {
		if _, ok := ParseLang(in); ok {
			t.Errorf("%q must be rejected", in)
		}
	}
}

func writeLocale(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadExternal(t *testing.T) {
	t.Cleanup(func() { loaded.Store(nil) })
	low, high := t.TempDir(), t.TempDir()
	writeLocale(t, low, "de_de.JSON", `{"menu.file": "Datei", "menu.file.settings": "Bearbeiten", "no.such.key": "x", "menu.file.close_db": ""}`)
	writeLocale(t, high, "DE_DE.json", `{"menu.file.settings": "Bearbeitung"}`)
	writeLocale(t, high, "ru_RU.json", `{"menu.file": "ФАЙЛ"}`)
	writeLocale(t, high, "broken_XX.json", `{}`)
	writeLocale(t, high, "fr_FR.json", `{"menu.file": 1}`)
	writeLocale(t, high, "notes.txt", `x`)
	LoadExternal([]string{low, filepath.Join(low, "missing"), high}, slog.New(slog.DiscardHandler))

	if !slices.Equal(Languages(), []Lang{"de_DE", "en_US", "ru_RU"}) {
		t.Fatalf("languages = %v", Languages())
	}
	checks := []struct {
		lang      Lang
		key, want string
	}{
		{"de_DE", "menu.file", "Datei"},
		{"de_DE", "menu.file.settings", "Bearbeitung"},
		{"de_DE", "menu.file.close_db", T(Default, "menu.file.close_db")},
		{"de_DE", "app.title", T(Default, "app.title")},
		{"ru_RU", "menu.file", "ФАЙЛ"},
		{"ru_RU", "menu.file.settings", "Настройки"},
	}
	for _, c := range checks {
		if got := T(c.lang, c.key); got != c.want {
			t.Errorf("%s %s = %q, want %q", c.lang, c.key, got, c.want)
		}
	}
	ext := External()
	if len(ext) != 2 || len(ext["de_DE"]) != 2 || ext["ru_RU"]["menu.file"] != "ФАЙЛ" {
		t.Errorf("external = %v", ext)
	}
	if _, ok := ext["de_DE"]["no.such.key"]; ok {
		t.Error("unknown key is loaded")
	}
	if got := Detect(func(k string) string { return map[string]string{"LANG": "de_de.UTF-8"}[k] }); got != "de_DE" {
		t.Errorf("detect = %q", got)
	}
}
