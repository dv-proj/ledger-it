package export

import (
	"context"
	"encoding/csv"
	"io"
	"strconv"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/i18n"
)

// bom — маркер UTF-8 (открытие в Excel без «кракозябр»).
const bom = "\xef\xbb\xbf"

// CSV — писатель формата CSV: UTF-8 с BOM, `;`, CRLF, блок `# ключ;значение`, пустая строка, заголовки на языке UI,
// затем одна строка на проводку (черновик — одна строка с пустыми колонками проводки).
type CSV struct{ tr Translate }

var _ dx.Writer = (*CSV)(nil)

// NewCSV создаёт писателя; tr задаёт язык заголовков (nil → i18n.Default).
func NewCSV(tr Translate) *CSV {
	if tr == nil {
		tr = NewTranslate(i18n.Default)
	}
	return &CSV{tr: tr}
}

// Write пишет выгрузку потоком: строка на проводку пишется сразу, справочники — из карт в памяти.
func (c *CSV) Write(ctx context.Context, w io.Writer, src dx.Source) error {
	info, err := src.Info(ctx)
	if err != nil {
		return err
	}
	dicts, err := src.Dictionaries(ctx)
	if err != nil {
		return err
	}
	ix := newDictIndex(dicts, info)

	cw := csv.NewWriter(w)
	cw.Comma, cw.UseCRLF = ';', true
	if err = c.writeHead(w, cw, info); err != nil {
		return err
	}

	row := make([]string, len(Columns))
	for t, terr := range src.Transactions(ctx) {
		if terr != nil {
			return terr
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = writeTxn(cw, row, t, ix); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// writeHead пишет BOM, блок сведений и строку заголовков.
func (c *CSV) writeHead(w io.Writer, cw *csv.Writer, info dx.Info) error {
	if _, err := io.WriteString(w, bom); err != nil {
		return err
	}
	for _, kv := range infoPairs(info) {
		if err := cw.Write([]string{"# " + kv[0], kv[1]}); err != nil {
			return err
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "\r\n"); err != nil { // пустая строка отделяет блок сведений от заголовков
		return err
	}
	return cw.Write(c.tr.Header())
}

// writeTxn пишет строки одной операции (строка на проводку, либо одна без проводок).
func writeTxn(cw *csv.Writer, row []string, t dx.Transaction, ix *dictIndex) error {
	fillOperation(row, t, ix)
	if t.IsDraft || len(t.Postings) == 0 {
		clear(row[PostingFrom:])
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	for _, p := range t.Postings {
		fillPosting(row, p, ix)
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// infoPairs — технические ключи и значения блока сведений (не локализуются).
func infoPairs(i dx.Info) [][2]string {
	return [][2]string{
		{"app_version", i.AppVersion},
		{"schema_version", strconv.Itoa(i.SchemaVersion)},
		{"export_format_version", strconv.Itoa(i.FormatVersion)},
		{"exported_at", dx.DateTimeString(i.ExportedAt)},
		{colDateFrom, dx.DateString(i.DateFrom)},
		{colDateTo, dx.DateString(i.DateTo)},
		{"language", string(i.Language)},
		{"base_commodity_code", string(i.BaseCommodityCode)},
	}
}

// id — идентификатор; 0 (нет ссылки) → пустая ячейка.
func id(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}

func boolCell(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// fillOperation заполняет колонки групп «Операция» и «Период».
func fillOperation(row []string, t dx.Transaction, ix *dictIndex) {
	var cpCode, cpName, cpKind string
	if cp, ok := ix.cparty[t.CounterpartyID]; ok {
		cpCode, cpName, cpKind = string(cp.Code), string(cp.Name), string(ix.cpKind[cp.KindID])
	}
	copy(row, []string{
		id(int64(t.ID)), dx.DateString(t.Date),
		string(t.Kind), ix.kindName(shared.TableTransactionKinds, string(t.Kind)),
		string(t.OperationType), ix.kindName(shared.TableOperationTypes, string(t.OperationType)),
		cpCode, cpName, cpKind, string(t.Description), id(int64(t.ReversesID)),
		boolCell(t.IsDraft), string(t.IdempotencyKey), dx.DateTimeString(t.CreatedAt), dx.DateTimeString(t.UpdatedAt),
	})
	per := []string{"", "", "", "", ""}
	if p, ok := ix.periods[t.PeriodID]; ok {
		per = []string{id(int64(p.ID)), dx.DateString(p.DateFrom), dx.DateString(p.DateTo), string(p.Status),
			ix.kindName(shared.TablePeriodStatuses, string(p.Status))}
	}
	copy(row[OpCols:], per)
}

// fillPosting заполняет колонки группы «Проводка».
func fillPosting(row []string, p dx.Posting, ix *dictIndex) {
	acc := ix.accounts[p.AccountID]
	com := ix.commodity[p.CommodityID]
	var cpCode, cpName string
	if cp, ok := ix.cparty[p.CounterpartyID]; ok {
		cpCode, cpName = string(cp.Code), string(cp.Name)
	}
	copy(row[PostingFrom:], []string{
		id(int64(p.LineNo)), id(int64(p.AccountID)), string(acc.DisplayCode), string(acc.Name),
		string(acc.Type), ix.kindName(shared.TableAccountTypes, string(acc.Type)),
		string(acc.Role), ix.kindName(shared.TableAccountRoles, string(acc.Role)),
		string(com.Code), string(com.Name),
		dx.QtyString(p.Qty, com.Scale), dx.ValueString(p.Value, ix.baseScale),
		cpCode, cpName, string(p.Memo),
	})
}
