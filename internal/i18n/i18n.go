// Package i18n хранит переводы интерфейса. Каждый язык — файл
// locales/<код>.json с плоским словарем «ключ → строка»; код языка
// (имя файла без расширения) показывается в меню «Язык» как есть.
// Чтобы добавить язык, достаточно положить новый файл в locales.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// Default — базовый язык: используется, если язык не выбран или неизвестен,
// и как запасной для ключей, отсутствующих в выбранном языке.
const Default = "RU_ru"

//go:embed locales/*.json
var localesFS embed.FS

// Messages — словарь переводов одного языка.
type Messages map[string]string

//nolint:gochecknoglobals // переводы загружаются один раз из встроенных файлов
var (
	catalog   = mustLoad(localesFS)
	languages = sortedLanguages(catalog)
)

func mustLoad(fsys fs.FS) map[string]Messages {
	files, err := fs.Glob(fsys, "locales/*.json")
	if err != nil {
		panic(err)
	}

	res := make(map[string]Messages, len(files))

	for _, f := range files {
		data, rerr := fs.ReadFile(fsys, f)
		if rerr != nil {
			panic(rerr)
		}

		var msgs Messages
		if rerr = json.Unmarshal(data, &msgs); rerr != nil {
			panic(fmt.Sprintf("i18n: parse %s: %v", f, rerr))
		}

		res[strings.TrimSuffix(path.Base(f), ".json")] = msgs
	}

	if _, ok := res[Default]; !ok {
		panic("i18n: default language " + Default + " not found")
	}

	return res
}

// sortedLanguages возвращает коды языков: базовый первым, остальные по алфавиту.
func sortedLanguages(c map[string]Messages) []string {
	res := make([]string, 0, len(c))

	for lang := range c {
		if lang != Default {
			res = append(res, lang)
		}
	}

	slices.Sort(res)

	return append([]string{Default}, res...)
}

// Languages возвращает коды доступных языков, базовый — первым.
func Languages() []string {
	return slices.Clone(languages)
}

// Normalize возвращает lang, если такой язык есть, иначе Default.
func Normalize(lang string) string {
	if _, ok := catalog[lang]; ok {
		return lang
	}

	return Default
}

// All возвращает полный словарь языка lang: недостающие ключи
// берутся из базового языка.
func All(lang string) Messages {
	res := maps.Clone(catalog[Default])
	maps.Copy(res, catalog[Normalize(lang)])

	return res
}

// T возвращает перевод key на язык lang. Параметры передаются парами
// «имя, значение» и подставляются вместо {имя}. Если ключа нет ни в lang,
// ни в базовом языке, возвращается сам ключ.
func T(lang, key string, params ...string) string {
	s, ok := catalog[Normalize(lang)][key]
	if !ok {
		s, ok = catalog[Default][key]
	}

	if !ok {
		return key
	}

	if len(params) == 0 {
		return s
	}

	pairs := make([]string, 0, len(params))
	for i := 0; i+1 < len(params); i += 2 {
		pairs = append(pairs, "{"+params[i]+"}", params[i+1])
	}

	return strings.NewReplacer(pairs...).Replace(s)
}
