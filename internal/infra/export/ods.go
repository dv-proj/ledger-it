package export

import (
	"archive/zip"
	"bufio"
	"context"
	"hash/crc32"
	"io"
	"strconv"
	"time"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

// MaxSheetRows — предел строк листа (LibreOffice, Excel), включая заголовок.
const MaxSheetRows = 1 << 20

// odsMime — тип документа (файл mimetype и корень манифеста).
const odsMime = "application/vnd.oasis.opendocument.spreadsheet"

// ODS — писатель электронной таблицы OpenDocument 1.2: собственный потоковый писатель ODS-XML поверх archive/zip.
// Листы: «Сведения», листы операций по периодам (строка на проводку), листы справочников.
type ODS struct {
	tr       Translate
	rowLimit int
}

var _ dx.Writer = (*ODS)(nil)

// NewODS создаёт писателя; tr задаёт язык заголовков и имён листов (nil → i18n.Default).
func NewODS(tr Translate) *ODS {
	if tr == nil {
		tr = NewTranslate(i18n.Default)
	}
	return &ODS{tr: tr, rowLimit: MaxSheetRows}
}

// WithRowLimit возвращает копию писателя с пределом строк листа n (с заголовком, не меньше 2) — для тестов переноса.
func (o *ODS) WithRowLimit(n int) *ODS {
	c := *o
	c.rowLimit = max(n, 2)
	return &c
}

// Write пишет пакет ODS: mimetype (первым, без сжатия), манифест, meta.xml, styles.xml, content.xml (потоком),
// settings.xml (закрепление заголовков; список листов известен только после content.xml).
func (o *ODS) Write(ctx context.Context, w io.Writer, src dx.Source) error {
	info, err := src.Info(ctx)
	if err != nil {
		return err
	}
	dicts, err := src.Dictionaries(ctx)
	if err != nil {
		return err
	}
	b := newBook(o.tr, o.rowLimit, info, dicts)

	zw := zip.NewWriter(w)
	if err := writeMimetype(zw); err != nil {
		return err
	}
	var mod time.Time
	if info.ExportedAt != 0 {
		mod = dx.TimeOfDateTime(info.ExportedAt)
	}
	parts := []struct {
		name  string
		write func(x *xw)
	}{
		{"META-INF/manifest.xml", func(x *xw) { x.raw(manifestXML) }},
		{"meta.xml", func(x *xw) { writeMeta(x, info) }},
		{"styles.xml", func(x *xw) { x.raw(stylesXML) }},
		{"content.xml", func(x *xw) { b.content(ctx, x, src) }},
		{"settings.xml", b.settings},
	}
	for _, p := range parts {
		if err := writePart(zw, p.name, mod, p.write); err != nil {
			return err
		}
	}
	return zw.Close()
}

// writeMimetype пишет mimetype без сжатия, без дескриптора данных и дополнительных полей (ODF 1.2, ч. 3, §3.3).
func writeMimetype(zw *zip.Writer) error {
	n := uint64(len(odsMime))
	f, err := zw.CreateRaw(&zip.FileHeader{Name: "mimetype", Method: zip.Store,
		CRC32: crc32.ChecksumIEEE([]byte(odsMime)), CompressedSize64: n, UncompressedSize64: n})
	if err != nil {
		return err
	}
	_, err = io.WriteString(f, odsMime)
	return err
}

func writePart(zw *zip.Writer, name string, mod time.Time, write func(x *xw)) error {
	f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: mod})
	if err != nil {
		return err
	}
	x := &xw{w: bufio.NewWriterSize(f, 64<<10)}
	write(x)
	if x.err != nil {
		return x.err
	}
	return x.w.Flush()
}

const manifestXML = xmlHeader +
	`<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">` +
	`<manifest:file-entry manifest:full-path="/" manifest:version="1.2" manifest:media-type="` + odsMime + `"/>` +
	`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>` +
	`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>` +
	`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
	`<manifest:file-entry manifest:full-path="settings.xml" manifest:media-type="text/xml"/>` +
	`</manifest:manifest>`

// stylesXML — общие стили: базовый стиль ячеек Default (родитель автоматических стилей content.xml).
const stylesXML = xmlHeader +
	`<office:document-styles ` + nsOffice + ` ` + nsStyle + ` ` + nsFo + ` office:version="1.2">` +
	`<office:styles><style:default-style style:family="table-cell"/>` +
	`<style:style style:name="Default" style:family="table-cell"/></office:styles>` +
	`</office:document-styles>`

// writeMeta пишет meta.xml: генератор, дата, версии программы, схемы и формата выгрузки (пользовательские свойства).
func writeMeta(x *xw, i dx.Info) {
	x.raw(xmlHeader + `<office:document-meta ` + nsOffice + ` ` + nsMeta + ` ` + nsDC + ` office:version="1.2"><office:meta>`)
	x.raw("<meta:generator>Ledger It/")
	x.esc(i.AppVersion)
	x.raw("</meta:generator>")
	if at := dx.DateTimeISOString(i.ExportedAt); at != "" {
		x.raw("<meta:creation-date>" + at + "</meta:creation-date><dc:date>" + at + "</dc:date>")
	}
	x.raw(`<meta:user-defined meta:name="LedgerIt.AppVersion" meta:value-type="string">`)
	x.esc(i.AppVersion)
	x.raw(`</meta:user-defined><meta:user-defined meta:name="LedgerIt.SchemaVersion" meta:value-type="float">` +
		strconv.Itoa(i.SchemaVersion) + `</meta:user-defined>` +
		`<meta:user-defined meta:name="LedgerIt.ExportFormatVersion" meta:value-type="float">` +
		strconv.Itoa(i.FormatVersion) + `</meta:user-defined>`)
	x.raw("</office:meta></office:document-meta>")
}
