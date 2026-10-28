package export

import (
	"bufio"
	"encoding/xml"
	"strconv"
	"strings"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Пространства имён ODF 1.2.
const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	nsOffice  = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"`
	nsStyle   = `xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"`
	nsText    = `xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"`
	nsTable   = `xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"`
	nsFo      = `xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"`
	nsNumber  = `xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0"`
	nsOf      = `xmlns:of="urn:oasis:names:tc:opendocument:xmlns:of:1.2"`
	nsMeta    = `xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0"`
	nsDC      = `xmlns:dc="http://purl.org/dc/elements/1.1/"`
	nsConfig  = `xmlns:config="urn:oasis:names:tc:opendocument:xmlns:config:1.0"`
)

// xw — запись XML в буфер с «липкой» ошибкой: после первой ошибки вызовы ничего не делают.
type xw struct {
	w   *bufio.Writer
	err error
}

func (x *xw) fail(err error) {
	if x.err == nil {
		x.err = err
	}
}

// raw пишет строку как есть (разметка или заведомо безопасный текст).
func (x *xw) raw(s string) {
	if x.err == nil {
		_, x.err = x.w.WriteString(s)
	}
}

// esc пишет текст с экранированием XML (годится и для атрибутов); недопустимые символы → U+FFFD.
func (x *xw) esc(s string) {
	if x.err == nil {
		x.err = xml.EscapeText(x.w, []byte(s))
	}
}

// attr пишет ` name="value"` с экранированием.
func (x *xw) attr(name, value string) {
	x.raw(" " + name + `="`)
	x.esc(value)
	x.raw(`"`)
}

// text пишет абзацы text:p: перевод строки — новый абзац, повторные/краевые пробелы — text:s, табуляция — text:tab.
func (x *xw) text(s string) {
	for line := range strings.SplitSeq(s, "\n") {
		x.raw("<text:p>")
		x.inline(strings.TrimSuffix(line, "\r"))
		x.raw("</text:p>")
	}
}

func (x *xw) inline(s string) {
	if !strings.ContainsAny(s, " \t") {
		x.esc(s)
		return
	}
	start := 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '\t':
			x.esc(s[start:i])
			x.raw("<text:tab/>")
			i++
			start = i
		case ' ':
			j := i
			for j < len(s) && s[j] == ' ' {
				j++
			}
			if j-i == 1 && i > 0 && j < len(s) { // одиночный пробел внутри строки — как есть
				i = j
				continue
			}
			x.esc(s[start:i])
			x.raw(`<text:s text:c="` + strconv.Itoa(j-i) + `"/>`)
			i, start = j, j
		default:
			i++
		}
	}
	x.esc(s[start:])
}

// cellKind — тип значения ячейки.
type cellKind uint8

const (
	cEmpty cellKind = iota
	cString
	cFloat // s — десятичная запись
	cDate  // s — YYYY-MM-DD или YYYY-MM-DDThh:mm:ss
	cBool
)

// cell — значение ячейки; ссылки на справочники (проверки, формулы) задаются колонкой листа.
type cell struct {
	kind  cellKind
	s     string
	style string
	b     bool
}

// Стили ячеек (automatic-styles в content.xml).
const (
	styleDate     = "ceD"
	styleDateTime = "ceDT"
	styleBool     = "ceB"
	styleHead     = "ceH"
	styleFormula  = "ceF"
	styleNumPref  = "ceN" // + scale
)

func strCell(s string) cell {
	if s == "" {
		return cell{}
	}
	return cell{kind: cString, s: s}
}

// idCell — идентификатор числом; 0 (нет ссылки) → пустая ячейка.
func idCell(v int64) cell {
	if v == 0 {
		return cell{}
	}
	return intCell(v)
}

func intCell(v int64) cell { return cell{kind: cFloat, s: strconv.FormatInt(v, 10)} }

// numCell — сумма или количество: точная десятичная запись по scale (без float64) и стиль с scale знаками.
func numCell(v int64, scale shared.Scale) cell {
	return cell{kind: cFloat, s: dx.Decimal(v, scale), style: styleNumPref + strconv.Itoa(int(scale))}
}

func dateCell(d shared.Date) cell {
	if d == 0 {
		return cell{}
	}
	return cell{kind: cDate, s: dx.DateString(d), style: styleDate}
}

func dateTimeCell(t shared.DateTime) cell {
	if t == 0 {
		return cell{}
	}
	return cell{kind: cDate, s: dx.DateTimeISOString(t), style: styleDateTime}
}

func flagCell(b bool) cell { return cell{kind: cBool, b: b, style: styleBool} }

// lookup — формула подстановки имени из справочника: INDEX(name; MATCH(ключ; key; 0)).
// Ключ — ячейка keyCol той же строки или (via) результат вложенной подстановки.
type lookup struct {
	keyCol    string // буквы колонки ключа
	keyRange  string
	nameRange string
	via       *lookup
}

func (l *lookup) write(x *xw, row string) {
	x.raw("INDEX(" + l.nameRange + ";MATCH(")
	if l.via != nil {
		l.via.write(x, row)
	} else {
		x.raw("[.$" + l.keyCol + row + "]")
	}
	x.raw(";" + l.keyRange + ";0))")
}

// colLetters — буквы колонки по индексу с 0 (0 → A, 26 → AA).
func colLetters(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// quoteSheet — имя листа в адресе ODF: в апострофах, апостроф удваивается.
func quoteSheet(name string) string { return "'" + strings.ReplaceAll(name, "'", "''") + "'" }

// writeRow пишет строку; пустые ячейки подряд сжимаются, хвостовые не пишутся.
// valid и links (могут быть nil) — проверка ввода и формула подстановки по колонкам.
func writeRow(x *xw, cells []cell, row int, valid []string, links []*lookup) {
	x.raw("<table:table-row>")
	rs := strconv.Itoa(row)
	empty := 0
	for i := range cells {
		c := &cells[i]
		if c.kind == cEmpty {
			empty++
			continue
		}
		writeEmpty(x, empty)
		empty = 0
		var v string
		var l *lookup
		if valid != nil {
			v, l = valid[i], links[i]
		}
		writeCell(x, c, rs, v, l)
	}
	x.raw("</table:table-row>")
}

func writeEmpty(x *xw, n int) {
	switch {
	case n == 1:
		x.raw("<table:table-cell/>")
	case n > 1:
		x.raw(`<table:table-cell table:number-columns-repeated="` + strconv.Itoa(n) + `"/>`)
	}
}

func writeCell(x *xw, c *cell, row, valid string, l *lookup) {
	x.raw("<table:table-cell")
	if l != nil && c.kind == cString { // формула с кэшированным значением
		x.raw(` table:style-name="` + styleFormula + `" table:formula="of:=`)
		l.write(x, row)
		x.raw(`" office:value-type="string"`)
		x.attr("office:string-value", c.s)
		x.raw(">")
		x.text(c.s)
		x.raw("</table:table-cell>")
		return
	}
	if c.style != "" {
		x.raw(` table:style-name="` + c.style + `"`)
	}
	if valid != "" {
		x.raw(` table:content-validation-name="` + valid + `"`)
	}
	switch c.kind {
	case cString:
		x.raw(` office:value-type="string">`)
		x.text(c.s)
	case cFloat:
		x.raw(` office:value-type="float" office:value="` + c.s + `"><text:p>` + c.s + "</text:p>")
	case cDate:
		x.raw(` office:value-type="date" office:date-value="` + c.s + `"><text:p>` + strings.Replace(c.s, "T", " ", 1) + "</text:p>")
	case cBool:
		if c.b {
			x.raw(` office:value-type="boolean" office:boolean-value="true"><text:p>TRUE</text:p>`)
		} else {
			x.raw(` office:value-type="boolean" office:boolean-value="false"><text:p>FALSE</text:p>`)
		}
	}
	x.raw("</table:table-cell>")
}
