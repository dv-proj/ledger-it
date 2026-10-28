package export

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// maxSheetName — предел длины имени листа (Excel).
const maxSheetName = 31

// sheetMeta — сведения о записанном листе для settings.xml и автофильтров (память — по числу листов).
type sheetMeta struct {
	name   string
	rows   int // с заголовком
	cols   int
	filter bool
}

// book — состояние записи content.xml.
type book struct {
	tr       Translate
	limit    int
	info     dx.Info
	ix       *dictIndex
	dicts    []*dictSheet
	infoName string          // имя листа «Сведения»
	current  shared.PeriodID // текущий период (лист с префиксом)
	scales   []shared.Scale  // scale числовых стилей
	used     map[string]bool // имена листов (без учёта регистра)
	sheets   []sheetMeta

	opsTypes []colType
	opsValid []string  // проверка ввода по колонке листа операций
	opsLinks []*lookup // формула подстановки по колонке листа операций
}

func newBook(tr Translate, limit int, info dx.Info, d dx.Dictionaries) *book {
	b := &book{tr: tr, limit: limit, info: info, ix: newDictIndex(d, info), dicts: dictSheets(d), used: map[string]bool{}}
	b.current = currentPeriod(d.Periods, shared.Date(int64(info.ExportedAt)/1_000_000)) //nolint:gosec // YYYYMMDD умещается в int32
	// имена Info и справочников резервируются до листов операций
	b.infoName = b.newName(b.tr(sheetKeyPrefix+"info"), "")
	for _, ds := range b.dicts {
		ds.name = b.newName(b.tr(sheetKeyPrefix+ds.key), "")
	}
	b.scales = []shared.Scale{0, b.ix.baseScale}
	for _, c := range d.Commodities {
		b.scales = append(b.scales, c.Scale)
	}
	slices.Sort(b.scales)
	b.scales = slices.Compact(b.scales)

	idx := func(name string) int { return slices.Index(Columns, name) }
	b.opsTypes = make([]colType, len(Columns))
	for i, c := range Columns {
		b.opsTypes[i] = opsColTypes[c]
	}
	b.opsValid = make([]string, len(Columns))
	b.opsLinks = make([]*lookup, len(Columns))
	for _, l := range opsLinks {
		k := idx(l.key)
		b.opsValid[k] = validName(l.dict, l.field)
		if l.name != "" {
			b.opsLinks[idx(l.name)] = &lookup{keyCol: colLetters(k), keyRange: rangeName(l.dict, l.field),
				nameRange: rangeName(l.dict, colName)}
		}
	}
	// вид контрагента — через контрагента: kind_id по коду, затем имя вида по kind_id
	b.opsLinks[idx("counterparty_kind_name")] = &lookup{keyRange: rangeName(dCpKinds, "id"), nameRange: rangeName(dCpKinds, colName),
		via: &lookup{keyCol: colLetters(idx(colCpCode)), keyRange: rangeName(dCounterparties, colCode),
			nameRange: rangeName(dCounterparties, "kind_id")}}
	return b
}

// currentPeriod — открытый период, содержащий today; если такого нет — первый открытый (0 — нет открытых).
func currentPeriod(ps []dx.Period, today shared.Date) shared.PeriodID {
	var first shared.PeriodID
	for _, p := range ps {
		if p.Status != shared.PeriodOpen {
			continue
		}
		if p.DateFrom <= today && today <= p.DateTo {
			return p.ID
		}
		if first == 0 {
			first = p.ID
		}
	}
	return first
}

// newName возвращает уникальное имя листа base+suffix: без `: \ / ? * [ ]`, не длиннее 31 символа.
func (b *book) newName(base, suffix string) string {
	base = strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune(`:\/?*[]`, r) {
			return '_'
		}
		return r
	}, base), "'")
	for k := 1; ; k++ {
		s := suffix
		if k > 1 {
			s += " (" + strconv.Itoa(k) + ")"
		}
		name := truncRunes(base, maxSheetName-utf8.RuneCountInString(s)) + s
		if key := strings.ToLower(name); !b.used[key] {
			b.used[key] = true
			return name
		}
	}
}

func truncRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:max(n, 0)]))
}

// periodSheet — базовое имя листа операций периода.
func (b *book) periodSheet(id shared.PeriodID) string {
	p, ok := b.ix.periods[id]
	if !ok {
		return b.tr(sheetKeyPrefix + "no_period")
	}
	name := dx.DateString(p.DateFrom) + " — " + dx.DateString(p.DateTo)
	if id == b.current {
		name = b.tr(sheetKeyPrefix+"current") + " " + name
	}
	return name
}

// content пишет content.xml; ошибки источника и отмена контекста попадают в x.err.
func (b *book) content(ctx context.Context, x *xw, src dx.Source) {
	x.raw(xmlHeader + `<office:document-content ` + nsOffice + ` ` + nsStyle + ` ` + nsText + ` ` + nsTable + ` ` + nsFo +
		` ` + nsNumber + ` ` + nsOf + ` office:version="1.2">`)
	b.styles(x)
	x.raw(`<office:body><office:spreadsheet>`)
	// подстановки ищут коды буквально: без регулярных выражений
	x.raw(`<table:calculation-settings table:use-regular-expressions="false"/>`)
	b.validations(x)
	b.infoSheet(x)
	if err := b.opsSheets(ctx, x, src); err != nil {
		x.fail(err)
		return
	}
	for _, d := range b.dicts {
		b.dictSheet(x, d)
	}
	b.namedRanges(x)
	b.databaseRanges(x)
	x.raw(`</office:spreadsheet></office:body></office:document-content>`)
}

// styles пишет автоматические стили: колонки по типу, числа по scale, даты, булевы, заголовок, формулы.
func (b *book) styles(x *xw) {
	x.raw(`<office:automatic-styles>`)
	for t, w := range colWidths {
		x.raw(`<style:style style:name="co` + strconv.Itoa(t) + `" style:family="table-column">` +
			`<style:table-column-properties fo:break-before="auto" style:column-width="` + w + `"/></style:style>`)
	}
	x.raw(`<style:style style:name="ta1" style:family="table"><style:table-properties table:display="true" ` +
		`style:writing-mode="lr-tb"/></style:style>`)
	for _, s := range b.scales {
		n := strconv.Itoa(int(s))
		x.raw(`<number:number-style style:name="N` + n + `"><number:number number:decimal-places="` + n +
			`" number:min-integer-digits="1"/></number:number-style>`)
		x.raw(`<style:style style:name="` + styleNumPref + n + `" style:family="table-cell" style:parent-style-name="Default" ` +
			`style:data-style-name="N` + n + `"/>`)
	}
	const ymd = `<number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/>` +
		`<number:text>-</number:text><number:day number:style="long"/>`
	x.raw(`<number:date-style style:name="ND">` + ymd + `</number:date-style>`)
	x.raw(`<number:date-style style:name="NDT">` + ymd + `<number:text> </number:text><number:hours number:style="long"/>` +
		`<number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text>` +
		`<number:seconds number:style="long"/></number:date-style>`)
	x.raw(`<number:boolean-style style:name="NB"><number:boolean/></number:boolean-style>`)
	x.raw(`<style:style style:name="` + styleDate + `" style:family="table-cell" style:parent-style-name="Default" ` +
		`style:data-style-name="ND"/>`)
	x.raw(`<style:style style:name="` + styleDateTime + `" style:family="table-cell" style:parent-style-name="Default" ` +
		`style:data-style-name="NDT"/>`)
	x.raw(`<style:style style:name="` + styleBool + `" style:family="table-cell" style:parent-style-name="Default" ` +
		`style:data-style-name="NB"/>`)
	x.raw(`<style:style style:name="` + styleHead + `" style:family="table-cell" style:parent-style-name="Default">` +
		`<style:table-cell-properties fo:background-color="#e6e6e6"/><style:text-properties fo:font-weight="bold"/></style:style>`)
	x.raw(`<style:style style:name="` + styleFormula + `" style:family="table-cell" style:parent-style-name="Default">` +
		`<style:text-properties fo:color="#808080" fo:font-style="italic"/></style:style>`)
	x.raw(`</office:automatic-styles>`)
}

// dictRange — адрес колонки field справочника dict без заголовка ($'Лист'.$A$2:.$A$n); пустой справочник — одна пустая ячейка.
func (b *book) dictRange(dict, field string) string {
	for _, d := range b.dicts {
		if d.key != dict {
			continue
		}
		c := "$" + colLetters(d.col(field)) + "$"
		return "$" + quoteSheet(d.name) + "." + c + "2:." + c + strconv.Itoa(max(d.n+1, 2))
	}
	return ""
}

// validations пишет проверки ввода (список из диапазона справочника) — до листов, диапазоны известны заранее.
func (b *book) validations(x *xw) {
	x.raw(`<table:content-validations>`)
	seen := map[string]bool{}
	for _, l := range opsLinks {
		name := validName(l.dict, l.field)
		if seen[name] {
			continue
		}
		seen[name] = true
		x.raw(`<table:content-validation table:name="` + name + `"`)
		x.attr("table:condition", "of:cell-content-is-in-list(["+b.dictRange(l.dict, l.field)+"])")
		x.raw(` table:allow-empty-cell="true" table:display-list="unsorted">` +
			`<table:error-message table:message-type="warning" table:display="true"/></table:content-validation>`)
	}
	x.raw(`</table:content-validations>`)
}

// openTable начинает лист: колонки с ширинами по типу, заголовок. formula — колонки формул (стиль по умолчанию).
func (b *book) openTable(x *xw, name string, types []colType, header []string, links []*lookup) {
	x.raw(`<table:table table:style-name="ta1"`)
	x.attr("table:name", name)
	x.raw(">")
	for i, t := range types {
		x.raw(`<table:table-column table:style-name="co` + strconv.Itoa(int(t)) + `"`)
		if links != nil && links[i] != nil {
			x.raw(` table:default-cell-style-name="` + styleFormula + `"`)
		}
		x.raw("/>")
	}
	x.raw("<table:table-row>")
	for _, h := range header {
		x.raw(`<table:table-cell table:style-name="` + styleHead + `" office:value-type="string">`)
		x.text(h)
		x.raw("</table:table-cell>")
	}
	x.raw("</table:table-row>")
}

func (b *book) closeTable(x *xw, name string, rows, cols int, filter bool) {
	x.raw("</table:table>")
	b.sheets = append(b.sheets, sheetMeta{name: name, rows: rows, cols: cols, filter: filter})
}

// infoSheet — первый лист: технический ключ, параметр на языке UI, значение.
func (b *book) infoSheet(x *xw) {
	i := b.info
	rows := []struct {
		key string
		v   cell
	}{
		{"app_version", strCell(i.AppVersion)},
		{"schema_version", intCell(int64(i.SchemaVersion))},
		{"export_format_version", intCell(int64(i.FormatVersion))},
		{"exported_at", dateTimeCell(i.ExportedAt)},
		{colDateFrom, dateCell(i.DateFrom)},
		{colDateTo, dateCell(i.DateTo)},
		{"language", strCell(string(i.Language))},
		{"base_commodity_code", strCell(string(i.BaseCommodityCode))},
	}
	name := b.infoName
	b.openTable(x, name, []colType{ctCode, ctName, ctText},
		[]string{b.tr(infoKeyPrefix + "key"), b.tr(infoKeyPrefix + "parameter"), b.tr(infoKeyPrefix + "value")}, nil)
	for n, r := range rows {
		writeRow(x, []cell{strCell(r.key), strCell(b.tr(infoKeyPrefix + r.key)), r.v}, n+2, nil, nil)
	}
	b.closeTable(x, name, len(rows)+1, 3, false)
}

// opsSheets пишет листы операций по ходу потока: смена периода закрывает лист; при пределе строк —
// продолжение «<имя> (2)»; операция не разрывается между листами.
func (b *book) opsSheets(ctx context.Context, x *xw, src dx.Source) error {
	var (
		open        bool
		pid         shared.PeriodID
		base, name  string
		part, rows  int
		header      = b.tr.Header()
		r           = make([]cell, len(Columns))
		openSheet   = func(n string) { name, rows = n, 1; b.openTable(x, name, b.opsTypes, header, b.opsLinks) }
		closeSheet  = func() { b.closeTable(x, name, rows, len(Columns), true) }
		writePosted = func() { rows++; writeRow(x, r, rows, b.opsValid, b.opsLinks) }
	)
	for t, terr := range src.Transactions(ctx) {
		if terr != nil {
			return terr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if x.err != nil {
			return x.err
		}
		n := max(len(t.Postings), 1)
		switch {
		case !open || t.PeriodID != pid:
			if open {
				closeSheet()
			}
			pid, base, part, open = t.PeriodID, b.periodSheet(t.PeriodID), 1, true
			openSheet(b.newName(base, ""))
		case rows+n > b.limit && rows > 1:
			closeSheet()
			part++
			openSheet(b.newName(base, " ("+strconv.Itoa(part)+")"))
		}
		b.fillOperation(r, t)
		if len(t.Postings) == 0 {
			clear(r[PostingFrom:])
			writePosted()
		}
		for _, p := range t.Postings {
			b.fillPosting(r, p)
			writePosted()
		}
	}
	if open {
		closeSheet()
	}
	return nil
}

// fillOperation заполняет колонки групп «Операция» и «Период» (порядок Columns).
func (b *book) fillOperation(r []cell, t dx.Transaction) {
	ix := b.ix
	var cpCode, cpName, cpKind string
	if cp, ok := ix.cparty[t.CounterpartyID]; ok {
		cpCode, cpName, cpKind = string(cp.Code), string(cp.Name), string(ix.cpKind[cp.KindID])
	}
	copy(r, []cell{
		idCell(int64(t.ID)), dateCell(t.Date),
		strCell(string(t.Kind)), strCell(ix.kindName(shared.TableTransactionKinds, string(t.Kind))),
		strCell(string(t.OperationType)), strCell(ix.kindName(shared.TableOperationTypes, string(t.OperationType))),
		strCell(cpCode), strCell(cpName), strCell(cpKind), strCell(string(t.Description)), idCell(int64(t.ReversesID)),
		flagCell(t.IsDraft), strCell(string(t.IdempotencyKey)), dateTimeCell(t.CreatedAt), dateTimeCell(t.UpdatedAt),
	})
	per := r[OpCols:PostingFrom]
	clear(per)
	if p, ok := ix.periods[t.PeriodID]; ok {
		copy(per, []cell{idCell(int64(p.ID)), dateCell(p.DateFrom), dateCell(p.DateTo), strCell(string(p.Status)),
			strCell(ix.kindName(shared.TablePeriodStatuses, string(p.Status)))})
	}
}

// fillPosting заполняет колонки группы «Проводка».
func (b *book) fillPosting(r []cell, p dx.Posting) {
	ix := b.ix
	acc := ix.accounts[p.AccountID]
	com := ix.commodity[p.CommodityID]
	var cpCode, cpName string
	if cp, ok := ix.cparty[p.CounterpartyID]; ok {
		cpCode, cpName = string(cp.Code), string(cp.Name)
	}
	copy(r[PostingFrom:], []cell{
		intCell(int64(p.LineNo)), idCell(int64(p.AccountID)), strCell(string(acc.DisplayCode)), strCell(string(acc.Name)),
		strCell(string(acc.Type)), strCell(ix.kindName(shared.TableAccountTypes, string(acc.Type))),
		strCell(string(acc.Role)), strCell(ix.kindName(shared.TableAccountRoles, string(acc.Role))),
		strCell(string(com.Code)), strCell(string(com.Name)),
		numCell(int64(p.Qty), com.Scale), numCell(int64(p.Value), ix.baseScale),
		strCell(cpCode), strCell(cpName), strCell(string(p.Memo)),
	})
}

// dictSheet пишет лист справочника.
func (b *book) dictSheet(x *xw, d *dictSheet) {
	header := make([]string, len(d.cols))
	for i, c := range d.cols {
		header[i] = b.fieldTitle(c)
	}
	b.openTable(x, d.name, d.types, header, nil)
	r := make([]cell, len(d.cols))
	for i := range d.n {
		d.fill(i, r)
		writeRow(x, r, i+2, nil, nil)
	}
	b.closeTable(x, d.name, d.n+1, len(d.cols), true)
}

// fieldTitle — заголовок поля справочника; нет перевода — имя поля как есть.
func (b *book) fieldTitle(f string) string {
	if s := b.tr(fieldKeyPrefix + f); s != fieldKeyPrefix+f {
		return s
	}
	return f
}

// namedRanges объявляет диапазоны справочников (dict_<справочник>_<поле>) в конце документа.
func (b *book) namedRanges(x *xw) {
	x.raw(`<table:named-expressions>`)
	for _, d := range b.dicts {
		for _, f := range d.named {
			x.raw(`<table:named-range table:name="` + rangeName(d.key, f) + `"`)
			x.attr("table:base-cell-address", "$"+quoteSheet(d.name)+".$A$1")
			x.attr("table:cell-range-address", b.dictRange(d.key, f))
			x.raw("/>")
		}
	}
	x.raw(`</table:named-expressions>`)
}

// databaseRanges пишет автофильтры листов (безымянные диапазоны листа, после листов).
func (b *book) databaseRanges(x *xw) {
	x.raw(`<table:database-ranges>`)
	for i, s := range b.sheets {
		if !s.filter {
			continue
		}
		q := quoteSheet(s.name)
		x.raw(`<table:database-range table:name="__Anonymous_Sheet_DB__` + strconv.Itoa(i) + `"`)
		x.attr("table:target-range-address", q+".A1:"+q+"."+colLetters(s.cols-1)+strconv.Itoa(s.rows))
		x.raw(` table:display-filter-buttons="true"/>`)
	}
	x.raw(`</table:database-ranges>`)
}

// settings пишет settings.xml: закреплённая первая строка на каждом листе.
func (b *book) settings(x *xw) {
	x.raw(xmlHeader + `<office:document-settings ` + nsOffice + ` ` + nsConfig + ` office:version="1.2"><office:settings>` +
		`<config:config-item-set config:name="ooo:view-settings"><config:config-item-map-indexed config:name="Views">` +
		`<config:config-item-map-entry><config:config-item config:name="ViewId" config:type="string">view1</config:config-item>` +
		`<config:config-item-map-named config:name="Tables">`)
	item := func(name, typ, v string) {
		x.raw(`<config:config-item config:name="` + name + `" config:type="` + typ + `">` + v + `</config:config-item>`)
	}
	for _, s := range b.sheets {
		x.raw(`<config:config-item-map-entry`)
		x.attr("config:name", s.name)
		x.raw(">")
		item("CursorPositionX", "int", "0")
		item("CursorPositionY", "int", "1")
		item("HorizontalSplitMode", "short", "0")
		item("VerticalSplitMode", "short", "2")
		item("HorizontalSplitPosition", "int", "0")
		item("VerticalSplitPosition", "int", "1")
		item("ActiveSplitRange", "short", "2")
		item("PositionLeft", "int", "0")
		item("PositionRight", "int", "0")
		item("PositionTop", "int", "0")
		item("PositionBottom", "int", "1")
		x.raw(`</config:config-item-map-entry>`)
	}
	x.raw(`</config:config-item-map-named>`)
	if len(b.sheets) > 0 {
		x.raw(`<config:config-item config:name="ActiveTable" config:type="string">`)
		x.esc(b.sheets[0].name)
		x.raw(`</config:config-item>`)
	}
	x.raw(`</config:config-item-map-entry></config:config-item-map-indexed>` +
		`</config:config-item-set></office:settings></office:document-settings>`)
}
