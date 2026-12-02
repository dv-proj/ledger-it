//go:build loadtest

package loadtest

import (
	"sort"
	"strconv"

	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// viewMonths - глубина окна просмотра: предшествующие документу месяцы.
const viewMonths = 6

// viewPrefix - префикс типа операции просмотра: такие замеры идут вместе с отчетами (чтение), а не с операциями сценария.
const viewPrefix = reportPrefix + "view_"

// viewDoc - последний разнесенный документ типа за месяц: по нему в конце месяца делаются разовые чтения.
type viewDoc struct {
	dateTime int64
	batch    ledger.BatchID
	list     func(from, to int64) error
}

// remember запоминает разнесенный документ типа op (последний за месяц); сами чтения - в views.
func (w *world) remember(op string, dateTime int64, batch ledger.BatchID, list func(from, to int64) error) {
	if w.viewDocs == nil {
		w.viewDocs = map[string]viewDoc{}
	}
	w.viewDocs[op] = viewDoc{dateTime, batch, list}
}

// views имитирует просмотр в конце месяца - по одному набору чтений на тип документа: список документов того же типа за
// 6 месяцев до последнего разнесенного документа типа, его проводки и один раз список «Проводки ГК» за то же окно.
// Так время чтений показывает рост БД, не умножая число запросов.
func (w *world) views() {
	ops := make([]string, 0, len(w.viewDocs))
	for op := range w.viewDocs {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	var latest int64
	for _, op := range ops {
		d := w.viewDocs[op]
		latest = max(latest, d.dateTime)
		from, ok := w.viewFrom(op, d.dateTime)
		if !ok {
			continue
		}
		query(w.rec, viewPrefix+op+"_docs", func() (struct{}, error) { return struct{}{}, d.list(from, d.dateTime) })
		if d.batch != 0 {
			query(w.rec, viewPrefix+op+"_entries", func() ([]ledger.Batch, error) {
				return w.svc.ListBatches(w.ctx, ledger.BatchFilter{Number: strconv.FormatInt(int64(d.batch), 10)})
			})
		}
	}
	if from, ok := w.viewFrom("gl_entries", latest); ok {
		query(w.rec, viewPrefix+"gl_entries", func() ([]ledger.Batch, error) {
			return w.svc.ListBatches(w.ctx, ledger.BatchFilter{DateFrom: from, DateTo: latest})
		})
	}
	w.viewDocs = nil
}

// viewFrom возвращает начало окна просмотра - 6 месяцев до dateTime; при неверной дате печатает ошибку.
func (w *world) viewFrom(op string, dateTime int64) (int64, bool) {
	t, err := database.ParseDateTime(dateTime)
	if err != nil {
		w.rec.failure(viewPrefix+op, nil, err)
		return 0, false
	}
	return dt(t.AddDate(0, -viewMonths, 0)), true
}

// viewPurch - запоминает для просмотра разнесенную закупки.
func (w *world) viewPurch(doc ledger.PurchTable) {
	w.remember("purch", doc.DateTime, doc.BatchID, func(from, to int64) error {
		_, err := w.svc.ListPurchTables(w.ctx, ledger.PurchFilter{DateFrom: from, DateTo: to})
		return err
	})
}

// viewSales - запоминает для просмотра разнесенную продажи.
func (w *world) viewSales(doc ledger.SalesTable) {
	w.remember("sales", doc.DateTime, doc.BatchID, func(from, to int64) error {
		_, err := w.svc.ListSalesTables(w.ctx, ledger.SalesFilter{DateFrom: from, DateTo: to})
		return err
	})
}

// viewInvent - запоминает для просмотра разнесенную складского журнала.
func (w *world) viewInvent(doc ledger.InventJournal) {
	w.remember("invent", doc.DateTime, doc.BatchID, func(from, to int64) error {
		_, err := w.svc.ListInventJournals(w.ctx, ledger.InventFilter{DateFrom: from, DateTo: to, Operation: doc.Operation.ID})
		return err
	})
}

// viewContract - запоминает для просмотра разнесенную операции договора. Список операций договора не ограничивается датой (в фильтре
// ее нет), поэтому окно применяется только к списку «Проводки ГК».
func (w *world) viewContract(doc ledger.ContractBatch) {
	w.remember("contract", doc.DateTime, doc.BatchID, func(_, _ int64) error {
		_, err := w.svc.ListContractBatches(w.ctx, ledger.ContractBatchFilter{Contract: doc.ContractID})
		return err
	})
}
