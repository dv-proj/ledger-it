package i18n

import (
	"maps"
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
