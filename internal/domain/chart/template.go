package chart

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// TemplateVar — подстановка в шаблоне.
type TemplateVar string

// Допустимые подстановки (domain/chart/README.md).
const (
	VarID            TemplateVar = "id"
	VarCode          TemplateVar = "code"
	VarName          TemplateVar = "name"
	VarCommodityID   TemplateVar = "commodity_id"
	VarCommodityCode TemplateVar = "commodity_code"
	VarCommodityName TemplateVar = "commodity_name"
)

// TemplateScope — где применяется шаблон: подстановки commodity_* разрешены только в шаблонах листа.
type TemplateScope int

// Области шаблонов.
const (
	ScopeGroup TemplateScope = iota
	ScopeItem
)

func (v TemplateVar) allowed(s TemplateScope) bool {
	switch v {
	case VarID, VarCode, VarName:
		return true
	case VarCommodityID, VarCommodityCode, VarCommodityName:
		return s == ScopeItem
	}
	return false
}

// TemplateData — значения подстановок.
type TemplateData struct {
	ID            shared.PurposeID
	Code          shared.Code
	Name          shared.Name
	CommodityID   shared.CommodityID
	CommodityCode shared.Code
	CommodityName shared.Name
}

type tplPart struct {
	text string      // литерал, если v == ""
	v    TemplateVar // подстановка
}

// CodeTemplate — разобранный шаблон кода или наименования автосчёта.
type CodeTemplate struct {
	raw   shared.TemplateText
	parts []tplPart
}

// ParseTemplate разбирает шаблон: {var}, {{ и }} — литеральные скобки. Синтаксическая ошибка → VALIDATION.
func ParseTemplate(s shared.TemplateText) (CodeTemplate, error) {
	t := CodeTemplate{raw: s}
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			t.parts = append(t.parts, tplPart{text: lit.String()})
			lit.Reset()
		}
	}
	src := string(s)
	for i := 0; i < len(src); i++ {
		switch c := src[i]; {
		case c == '{' && i+1 < len(src) && src[i+1] == '{':
			lit.WriteByte('{')
			i++
		case c == '}' && i+1 < len(src) && src[i+1] == '}':
			lit.WriteByte('}')
			i++
		case c == '{':
			end := strings.IndexByte(src[i:], '}')
			if end < 0 {
				return CodeTemplate{}, shared.Validation("template", "unclosed '{' in template "+strconv.Quote(src)).Reason("TEMPLATE_UNCLOSED_BRACE")
			}
			name := src[i+1 : i+end]
			if strings.ContainsRune(name, '{') {
				return CodeTemplate{}, shared.Validation("template", "unexpected '{' in template "+strconv.Quote(src)).Reason("TEMPLATE_UNEXPECTED_OPEN")
			}
			flush()
			t.parts = append(t.parts, tplPart{v: TemplateVar(name)})
			i += end
		case c == '}':
			return CodeTemplate{}, shared.Validation("template", "unexpected '}' in template "+strconv.Quote(src)).Reason("TEMPLATE_UNEXPECTED_CLOSE")
		default:
			lit.WriteByte(c)
		}
	}
	flush()
	return t, nil
}

// String возвращает исходный текст шаблона.
func (t CodeTemplate) String() shared.TemplateText { return t.raw }

// Validate проверяет подстановки области scope и литералы: без '|' и текущего разделителя.
func (t CodeTemplate) Validate(scope TemplateScope, sep shared.Separator) error {
	for _, p := range t.parts {
		if p.v != "" {
			if !p.v.allowed(scope) {
				return shared.Validation("template", "unknown substitution {"+string(p.v)+"} in template "+strconv.Quote(string(t.raw))).Reason("TEMPLATE_UNKNOWN_SUBST").With("name", string(p.v))
			}
			continue
		}
		if strings.Contains(p.text, shared.CodeDelimiter) || (sep != "" && strings.Contains(p.text, string(sep))) {
			return shared.Validation("template", "template "+strconv.Quote(string(t.raw))+" contains '|' or the display separator").Reason("TEMPLATE_HAS_SEPARATOR")
		}
	}
	return nil
}

// HasSeparator — встречается ли sep в литеральных частях шаблона (для проверки смены разделителя).
func (t CodeTemplate) HasSeparator(sep shared.Separator) bool {
	for _, p := range t.parts {
		if p.v == "" && strings.Contains(p.text, string(sep)) {
			return true
		}
	}
	return false
}

// Render подставляет значения; результат ещё не нормализован (см. NormalizeCode).
func (t CodeTemplate) Render(d TemplateData) string {
	var b strings.Builder
	for _, p := range t.parts {
		switch p.v {
		case "":
			b.WriteString(p.text)
		case VarID:
			b.WriteString(strconv.FormatInt(int64(d.ID), 10))
		case VarCode:
			b.WriteString(string(d.Code))
		case VarName:
			b.WriteString(string(d.Name))
		case VarCommodityID:
			b.WriteString(strconv.FormatInt(int64(d.CommodityID), 10))
		case VarCommodityCode:
			b.WriteString(string(d.CommodityCode))
		case VarCommodityName:
			b.WriteString(string(d.CommodityName))
		}
	}
	return b.String()
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// NormalizeCode приводит результат шаблона к коду: '|' и разделитель → '_', обрезка пробелов и длины до 64.
func NormalizeCode(raw string, sep shared.Separator) (shared.Code, error) {
	raw = strings.ReplaceAll(raw, shared.CodeDelimiter, "_")
	if sep != "" {
		raw = strings.ReplaceAll(raw, string(sep), "_")
	}
	raw = strings.TrimSpace(truncate(strings.TrimSpace(raw), shared.MaxCodeLen))
	if raw == "" {
		return "", shared.Validation("template", "rendered code is empty").Reason("TEMPLATE_RENDERED_EMPTY")
	}
	return shared.Code(raw), nil
}

// NormalizeName обрезает пробелы по краям результата шаблона наименования.
func NormalizeName(raw string) shared.Name { return shared.Name(strings.TrimSpace(raw)) }

// UniqueCode добавляет к base суффикс _2, _3, … пока taken(code) истинно; длина остаётся ≤ 64.
func UniqueCode(base shared.Code, taken func(shared.Code) bool) shared.Code {
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		suffix := "_" + strconv.Itoa(n)
		c := shared.Code(truncate(string(base), shared.MaxCodeLen-len(suffix)) + suffix)
		if !taken(c) {
			return c
		}
	}
}
