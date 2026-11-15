// Package i18n - локализация интерфейса: встроенные файлы локалей и перевод ключей.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localesFS embed.FS

// Lang - идентификатор языка (имя файла локали без расширения, например "en_US").
type Lang string

// Default - язык по умолчанию и язык, на который переводы откатываются при отсутствии ключа.
const Default Lang = "en_US"

// catalog - переводы по языкам.
type catalog map[Lang]map[string]string

// loadCatalog читает все встроенные локали один раз; результат неизменяем.
var loadCatalog = sync.OnceValues(func() (catalog, error) {
	return readCatalog(localesFS, "locales")
})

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

// Languages возвращает отсортированный список доступных языков.
func Languages() []Lang {
	c, _ := loadCatalog()
	langs := make([]Lang, 0, len(c))
	for l := range c {
		langs = append(langs, l)
	}
	slices.Sort(langs)
	return langs
}

// Exists сообщает, есть ли локаль для языка.
func Exists(lang Lang) bool {
	c, _ := loadCatalog()
	_, ok := c[lang]
	return ok
}

// T возвращает перевод ключа; если его нет - перевод на язык по умолчанию, иначе сам ключ.
func T(lang Lang, key string) string {
	c, _ := loadCatalog()
	if s, ok := c[lang][key]; ok {
		return s
	}
	if s, ok := c[Default][key]; ok {
		return s
	}
	return key
}

// Detect определяет начальный язык по переменным LC_ALL, LC_MESSAGES, LANG
// (например, "ru_RU.UTF-8" -> "ru_RU"); если подходящей локали нет - Default.
func Detect(getenv func(string) string) Lang {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := getenv(name)
		if v == "" {
			continue
		}
		v, _, _ = strings.Cut(v, ".")
		v, _, _ = strings.Cut(v, "@")
		if l := Lang(v); Exists(l) {
			return l
		}
	}
	return Default
}
