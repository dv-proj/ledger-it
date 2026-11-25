package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// numberCases - фильтры по номеру для документов с id 1..12: подстрока десятичной записи id, пробелы по краям
// отбрасываются, пустое значение и нецифровая строка.
var numberCases = []struct {
	name   string
	number string
	want   []int64
}{
	{"empty", "", []int64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}},
	{"spaces only", "  ", []int64{12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}},
	{"one digit", "1", []int64{12, 11, 10, 1}},
	{"padded", " 2 ", []int64{12, 2}},
	{"two digits", "12", []int64{12}},
	{"absent", "13", nil},
	{"not digits", "a", nil},
	{"sql wildcard is literal", "%", nil},
}

// checkNumberCases сравнивает результат list для каждого фильтра numberCases; ids возвращает id документов списка.
// Ожидаемые id ограничиваются существующими (first - наименьший id среди созданных документов).
func checkNumberCases(t *testing.T, first int64, list func(number string) []int64) {
	t.Helper()
	for _, tc := range numberCases {
		var want []int64
		for _, id := range tc.want {
			if id >= first {
				want = append(want, id)
			}
		}
		if got := list(tc.number); !reflect.DeepEqual(got, want) && (len(got) != 0 || len(want) != 0) {
			t.Errorf("%s (%q): ids = %v, want %v", tc.name, tc.number, got, want)
		}
	}
}

func TestListPurchTablesByNumber(t *testing.T) {
	env := newPurchEnv(t)
	for range 12 {
		env.newP(ledger.PurchInput{})
	}
	checkNumberCases(t, 1, func(number string) []int64 {
		list, err := env.svc.ListPurchTables(env.ctx, ledger.PurchFilter{Number: number})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, p := range list {
			ids = append(ids, int64(p.ID))
		}
		return ids
	})
}

func TestListSalesTablesByNumber(t *testing.T) {
	env := newSalesEnv(t)
	for range 12 {
		env.newS(ledger.SalesInput{})
	}
	checkNumberCases(t, 1, func(number string) []int64 {
		list, err := env.svc.ListSalesTables(env.ctx, ledger.SalesFilter{Number: number})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, s := range list {
			ids = append(ids, int64(s.ID))
		}
		return ids
	})
}

func TestListInventJournalsByNumber(t *testing.T) {
	env := newInventEnv(t)
	for range 12 {
		env.newJ(env.in())
	}
	checkNumberCases(t, 1, func(number string) []int64 {
		list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{Number: number})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, j := range list {
			ids = append(ids, int64(j.ID))
		}
		return ids
	})
}

func TestListExchangesByNumber(t *testing.T) {
	env := exchangeEnv(t)
	// Нумерация обменов в БД уже начата: создаем до id 12 и проверяем только созданные.
	first := int64(0)
	for last := int64(0); last < 12; {
		last = int64(env.newEx(env.exIn()).ID)
		if first == 0 {
			first = last
		}
	}
	checkNumberCases(t, first, func(number string) []int64 {
		list, err := env.svc.ListExchanges(env.ctx, ledger.ExchangeFilter{Number: number})
		if err != nil {
			t.Fatal(err)
		}
		var ids []int64
		for _, x := range list {
			ids = append(ids, int64(x.ID))
		}
		return ids
	})
}

// Примечание операции разноски без примечания документа - только номер документа.
func TestPostedBatchNotesWithoutDocumentNote(t *testing.T) {
	env := newPurchEnv(t)
	in := env.in(env.goodsLine(1, 100))
	in.Note = ""
	p := env.postP(env.newP(in).ID)
	if got, want := env.batchOf(p.BatchID).Notes, "№"+itoa(int64(p.ID)); got != want {
		t.Errorf("batch notes = %q, want %q", got, want)
	}
}
