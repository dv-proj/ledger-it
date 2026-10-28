package settings

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Шаблоны форматов по умолчанию.
const (
	DefaultDateFormat = "DD.MM.YYYY"
	DefaultTimeFormat = "HH:mm:ss"
)

// maxFormatLen — наибольшая длина шаблона в символах.
const maxFormatLen = 32

// Токены шаблонов (длинные первыми): вид токена → тексты.
var (
	yearTokens   = []string{"YYYY", "YY"}
	monthTokens  = []string{"MM", "M"}
	dayTokens    = []string{"DD", "D"}
	hourTokens   = []string{"HH", "H", "hh", "h"}
	minuteTokens = []string{"mm", "m"}
	secondTokens = []string{"ss", "s"}
	ampmTokens   = []string{"A", "a"}
)

// tokenCounts разбирает шаблон и считает токены каждого вида; ok == false, если шаблон пуст, длиннее
// maxFormatLen или литерал — буква либо цифра. Литералом считается любой другой символ.
func tokenCounts(p string, kinds ...[]string) (counts []int, ok bool) {
	if p == "" || utf8.RuneCountInString(p) > maxFormatLen {
		return nil, false
	}
	counts = make([]int, len(kinds))
	for rest := p; rest != ""; {
		matched := false
		for i, texts := range kinds {
			for _, t := range texts {
				if strings.HasPrefix(rest, t) {
					counts[i]++
					rest = rest[len(t):]
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if matched {
			continue
		}
		r, size := utf8.DecodeRuneInString(rest)
		if r == utf8.RuneError || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return nil, false
		}
		rest = rest[size:]
	}
	return counts, true
}

// ValidDateFormat — шаблон даты допустим: по одному токену года (YYYY, YY), месяца (MM, M) и дня (DD, D),
// остальные символы — литералы (не буквы и не цифры).
func ValidDateFormat(p string) bool {
	c, ok := tokenCounts(p, yearTokens, monthTokens, dayTokens)
	return ok && c[0] == 1 && c[1] == 1 && c[2] == 1
}

// ValidTimeFormat — шаблон времени допустим: часы (HH, H, hh, h) и минуты (mm, m) обязательны, секунды
// (ss, s) и AM/PM (A, a) — не более одного раза.
func ValidTimeFormat(p string) bool {
	c, ok := tokenCounts(p, hourTokens, minuteTokens, secondTokens, ampmTokens)
	return ok && c[0] == 1 && c[1] == 1 && c[2] <= 1 && c[3] <= 1
}
