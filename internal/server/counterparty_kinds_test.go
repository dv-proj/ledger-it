package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// kindList читает виды контрагентов через Dictionary.ListKinds (по алфавиту).
func (e *env) kindList() []string {
	e.t.Helper()
	var res []string
	for _, it := range must(e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: "counterparty_kinds"})).Items {
		if it.Code != it.Name {
			e.t.Fatalf("kind %q != name %q", it.Code, it.Name)
		}
		res = append(res, it.Name)
	}
	return res
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// CRUD видов контрагентов: создание, чтение (по алфавиту), переименование с переносом на контрагентов,
// удаление и защита используемых.
func TestCounterpartyKindsCRUD(t *testing.T) {
	e := newDemoEnv(t)
	if k := e.kindList(); len(k) != 7 {
		t.Fatalf("default kinds: %v", k)
	}

	// Create + Read: новый вид в списке, список по алфавиту
	must(e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Kind: "Aid fund"}))
	list := e.kindList()
	if len(list) != 8 || !contains(list, "Aid fund") {
		t.Fatalf("after create: %v", list)
	}
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1]) > strings.ToLower(list[i]) {
			t.Errorf("not alphabetical: %v", list)
		}
	}

	// дубликат (без учёта регистра) и пустое/некрасивое значение
	_, err := e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Kind: "aid FUND"})
	wantErr(t, err, "CONFLICT")
	_, err = e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Kind: " "})
	wantErr(t, err, "VALIDATION")
	_, err = e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Kind: " padded "})
	wantErr(t, err, "VALIDATION")

	// Update: переименование переносится на контрагентов
	cp := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "FUND1", Name: "Fund 1", Kind: "Aid fund"}))
	must(e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Kind: "Aid fund", NewKind: "Zeta fund"}))
	list = e.kindList()
	if contains(list, "Aid fund") || !contains(list, "Zeta fund") {
		t.Fatalf("not renamed: %v", list)
	}
	if got := must(e.dict.GetCounterparty(e.ctx, &ledgerv1.GetCounterpartyRequest{Id: cp.Id})).Kind; got != "Zeta fund" {
		t.Fatalf("counterparty kind %q", got)
	}
	_, err = e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Kind: "nope", NewKind: "X"})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Kind: "Zeta fund", NewKind: "bank"})
	wantErr(t, err, "CONFLICT")
	// смена регистра собственного значения допустима
	must(e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Kind: "Zeta fund", NewKind: "ZETA FUND"}))

	// использованный вид удалить нельзя, после освобождения — можно
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Kind: "ZETA FUND"})
	wantErr(t, err, "CONFLICT")
	other := "Other"
	must(e.dict.UpdateCounterparty(e.ctx, &ledgerv1.UpdateCounterpartyRequest{Id: cp.Id, Kind: &other}))
	must(e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Kind: "ZETA FUND"}))
	if list = e.kindList(); len(list) != 7 {
		t.Fatalf("after delete: %v", list)
	}
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Kind: "ZETA FUND"})
	wantErr(t, err, "NOT_FOUND")
	// контрагента с несуществующим видом создать нельзя
	_, err = e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "F2", Name: "F2", Kind: "ZETA FUND"})
	wantErr(t, err, "VALIDATION")
}
