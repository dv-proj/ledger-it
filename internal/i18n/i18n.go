// Package i18n - локализация интерфейса: встроенные и внешние файлы локалей и перевод ключей.
package i18n

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed locales/*.json
var localesFS embed.FS

// Lang - идентификатор языка (имя файла локали без расширения, например "en_US").
type Lang string

// Default - язык по умолчанию и язык, на который переводы откатываются при отсутствии ключа.
const Default Lang = "en_US"

// catalog - переводы по языкам.
type catalog map[Lang]map[string]string

// catalogs - все переводы (встроенные с наложенными внешними) и отдельно внешние.
type catalogs struct {
	all      catalog
	external catalog
}

// loadCatalog читает все встроенные локали один раз; результат неизменяем.
var loadCatalog = sync.OnceValues(func() (catalog, error) {
	return readCatalog(localesFS, "locales")
})

// loaded - переводы с внешними локалями после LoadExternal; nil - только встроенные.
var loaded atomic.Pointer[catalogs]

// current возвращает действующие переводы.
func current() *catalogs {
	if c := loaded.Load(); c != nil {
		return c
	}
	c, _ := loadCatalog()
	return &catalogs{all: c}
}

func readCatalog(fsys fs.FS, dir string) (catalog, error) {
	files, err := fs.Glob(fsys, dir+"/*.json")
	if err != nil {
		return nil, fmt.Errorf("list locale files: %w", err)
	}
	res := make(catalog, len(files))
	for _, f := range files {
		data, rerr := fs.ReadFile(fsys, f)
		if rerr != nil {
			return nil, fmt.Errorf("read locale %s: %w", f, rerr)
		}
		var m map[string]string
		if err = json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("parse locale %s: %w", f, err)
		}
		name := strings.TrimSuffix(f[len(dir)+1:], ".json")
		res[Lang(name)] = m
	}
	return res, nil
}

// langPattern - допустимое имя языка: код языка и код страны через "_", регистр любой.
var langPattern = regexp.MustCompile(`^([A-Za-z]{2,3})_([A-Za-z]{2})$`)

// ParseLang приводит имя языка к виду "xx_XX" без учета регистра ("ru_ru" -> "ru_RU");
// false - имя не похоже на язык.
func ParseLang(s string) (Lang, bool) {
	m := langPattern.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return Lang(strings.ToLower(m[1]) + "_" + strings.ToUpper(m[2])), true
}

// LoadExternal читает внешние локали *.json из каталогов dirs и накладывает их на встроенные: новый язык
// добавляется, ключи существующего заменяются. Каталоги идут по возрастанию приоритета: одинаковый ключ из
// более позднего каталога побеждает. Отсутствующий каталог пропускается; файл с неверным именем или
// содержимым пропускается с предупреждением в лог. Пустые значения и неизвестные ключи (которых нет в
// Default) не загружаются; пропущенные ключи берутся из Default. Вызывается при запуске до работы с языками.
func LoadExternal(dirs []string, log *slog.Logger) {
	base, err := loadCatalog()
	if err != nil {
		log.Error("failed to load built-in locales", "err", err)
		return
	}
	ext := catalog{}
	for _, dir := range dirs {
		readExternalDir(dir, base[Default], ext, log)
	}
	all := maps.Clone(base)
	for lang, m := range ext {
		merged := maps.Clone(base[lang])
		if merged == nil {
			merged = make(map[string]string, len(m))
		}
		maps.Copy(merged, m)
		all[lang] = merged
		if missing := len(base[Default]) - countKnown(merged, base[Default]); missing > 0 {
			log.Info("external locale lacks keys, English is used for them", "lang", lang, "missing", missing)
		}
	}
	loaded.Store(&catalogs{all: all, external: ext})
}

// readExternalDir читает локали одного каталога в ext.
func readExternalDir(dir string, known map[string]string, ext catalog, log *slog.Logger) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Warn("failed to read locale dir", "dir", dir, "err", err)
		}
		return
	}
	for _, e := range entries {
		suffix := filepath.Ext(e.Name())
		if e.IsDir() || !strings.EqualFold(suffix, ".json") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), suffix)
		path := filepath.Join(dir, e.Name())
		lang, ok := ParseLang(name)
		if !ok {
			log.Warn("locale file name is not a language (xx_XX), skipped", "file", path)
			continue
		}
		m, rerr := readExternalFile(path)
		if rerr != nil {
			log.Warn("locale file is skipped", "file", path, "err", rerr)
			continue
		}
		if ext[lang] == nil {
			ext[lang] = make(map[string]string, len(m))
		}
		if unknown := mergeKnown(ext[lang], m, known); unknown > 0 {
			log.Warn("locale file has unknown keys, they are ignored", "file", path, "unknown", unknown)
		}
		log.Info("external locale loaded", "lang", lang, "file", path)
	}
}

// mergeKnown копирует в dst непустые значения src с ключами из known; возвращает число неизвестных ключей.
func mergeKnown(dst, src, known map[string]string) int {
	unknown := 0
	for k, v := range src {
		if _, ok := known[k]; !ok {
			unknown++
			continue
		}
		if v != "" {
			dst[k] = v
		}
	}
	return unknown
}

// readExternalFile читает файл локали: JSON-объект со строковыми значениями.
func readExternalFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	var m map[string]string
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	return m, nil
}

// countKnown считает ключи known, которые есть в m.
func countKnown(m, known map[string]string) int {
	n := 0
	for k := range known {
		if _, ok := m[k]; ok {
			n++
		}
	}
	return n
}

// External возвращает внешние переводы по языкам (только ключи из внешних файлов); результат не изменять.
func External() map[Lang]map[string]string {
	return current().external
}

// Languages возвращает отсортированный список доступных языков.
func Languages() []Lang {
	return slices.Sorted(maps.Keys(current().all))
}

// Exists сообщает, есть ли локаль для языка.
func Exists(lang Lang) bool {
	_, ok := current().all[lang]
	return ok
}

// T возвращает перевод ключа; если его нет - перевод на язык по умолчанию, иначе сам ключ.
func T(lang Lang, key string) string {
	c := current().all
	if s, ok := c[lang][key]; ok {
		return s
	}
	if s, ok := c[Default][key]; ok {
		return s
	}
	return key
}

// Detect определяет начальный язык по переменным LC_ALL, LC_MESSAGES, LANG
// (например, "ru_RU.UTF-8" -> "ru_RU", регистр не важен); если подходящей локали нет - Default.
func Detect(getenv func(string) string) Lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := getenv(name)
		if v == "" {
			continue
		}
		v, _, _ = strings.Cut(v, ".")
		v, _, _ = strings.Cut(v, "@")
		if l, ok := ParseLang(v); ok && Exists(l) {
			return l
		}
	}
	return Default
}
