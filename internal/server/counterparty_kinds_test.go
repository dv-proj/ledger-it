package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// kindNames читает виды контрагентов через Dictionary.ListKinds (порядок — по алфавиту наименования).
func (e *env) kindNames() ([]string, map[string]string) {
	e.t.Helper()
	res := must(e.dict.ListKinds(e.ctx, &ledgerv1.ListKindsRequest{Table: "counterparty_kinds"}))
	var names []string
	byCode := map[string]string{}
	for _, it := range res.Items {
		names = append(names, it.Name)
		byCode[it.Code] = it.Name
	}
	return names, byCode
}

// CRUD видов контрагентов: создание, чтение (по алфавиту), изменение наименования, удаление, защита использованных.
func TestCounterpartyKindsCRUD(t *testing.T) {
	e := newDemoEnv(t)
	names0, _ := e.kindNames()
	if len(names0) != 7 {
		t.Fatalf("default kinds: %v", names0)
	}

	// Create + Read: новый вид в списке, список по алфавиту
	k := must(e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Code: "ngo", Name: "Aid fund"}))
	if k.Code != "ngo" || k.Name != "Aid fund" {
		t.Fatalf("created %+v", k)
	}
	names, byCode := e.kindNames()
	if len(names) != 8 || byCode["ngo"] != "Aid fund" {
		t.Fatalf("after create: %v", names)
	}
	for i := 1; i < len(names); i++ {
		if strings.ToLower(names[i-1]) > strings.ToLower(names[i]) {
			t.Errorf("not alphabetical: %v", names)
		}
	}

	// дубликаты: код и наименование (без учёта регистра)
	_, err := e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Code: "ngo", Name: "Other"})
	wantErr(t, err, "CONFLICT")
	_, err = e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Code: "ngo2", Name: "aid FUND"})
	wantErr(t, err, "CONFLICT")
	// валидация
	_, err = e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Code: "x", Name: " "})
	wantErr(t, err, "VALIDATION")
	_, err = e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Code: "", Name: "Empty code"})
	wantErr(t, err, "INVALID_CODE")

	// Update: наименование меняется, код нет; несуществующий — NOT_FOUND; занятое наименование — CONFLICT
	k = must(e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Code: "ngo", Name: "Zeta fund"}))
	if k.Name != "Zeta fund" {
		t.Fatalf("updated %+v", k)
	}
	if _, byCode = e.kindNames(); byCode["ngo"] != "Zeta fund" {
		t.Fatalf("not renamed: %v", byCode)
	}
	_, err = e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Code: "nope", Name: "X"})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Code: "ngo", Name: byCode["bank"]})
	wantErr(t, err, "CONFLICT")

	// использованный вид удалить нельзя, после освобождения — можно
	cp := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "FUND1", Name: "Fund 1", Kind: "ngo"}))
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Code: "ngo"})
	wantErr(t, err, "CONFLICT")
	kind := "other"
	must(e.dict.UpdateCounterparty(e.ctx, &ledgerv1.UpdateCounterpartyRequest{Id: cp.Id, Kind: &kind}))

	// Delete
	must(e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Code: "ngo"}))
	if names, _ = e.kindNames(); len(names) != 7 {
		t.Fatalf("after delete: %v", names)
	}
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Code: "ngo"})
	wantErr(t, err, "NOT_FOUND")
	// контрагента с удалённым видом создать нельзя
	_, err = e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "F2", Name: "F2", Kind: "ngo"})
	wantErr(t, err, "VALIDATION")
	// встроенный вид без контрагентов тоже удаляется (логика кода на значения не завязана)
	must(e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Code: "government"}))
}
