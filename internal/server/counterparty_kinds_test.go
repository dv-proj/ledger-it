package server_test

import (
	"strings"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// kindList читает виды контрагентов (по алфавиту): наименования и id по наименованию.
func (e *env) kindList() ([]string, map[string]int64) {
	e.t.Helper()
	var names []string
	ids := map[string]int64{}
	for _, it := range must(e.dict.ListCounterpartyKinds(e.ctx, &ledgerv1.Empty{})).Items {
		names = append(names, it.Name)
		ids[it.Name] = it.Id
	}
	return names, ids
}

// CRUD видов контрагентов: создание, чтение (по алфавиту), переименование, удаление и защита используемых.
func TestCounterpartyKindsCRUD(t *testing.T) {
	e := newDemoEnv(t)
	list, ids := e.kindList()
	if len(list) != 7 || ids["Employer"] != 1 || ids["Private person"] != 4 {
		t.Fatalf("default kinds: %v %v", list, ids)
	}

	// Create + Read: новый вид получает следующий id, список по алфавиту
	k := must(e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Name: "Aid fund"}))
	if k.Id != 8 || k.Name != "Aid fund" {
		t.Fatalf("created %+v", k)
	}
	list, _ = e.kindList()
	if len(list) != 8 {
		t.Fatalf("after create: %v", list)
	}
	for i := 1; i < len(list); i++ {
		if strings.ToLower(list[i-1]) > strings.ToLower(list[i]) {
			t.Errorf("not alphabetical: %v", list)
		}
	}

	// дубликат (без учёта регистра), пустое и «некрасивое» наименование
	for _, name := range []string{"aid FUND", " ", " padded "} {
		_, err := e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Name: name})
		if name == "aid FUND" {
			wantErr(t, err, "CONFLICT")
		} else {
			wantErr(t, err, "VALIDATION")
		}
	}

	// Update: переименование не меняет id; контрагент остаётся привязанным
	cp := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "FUND1", Name: "Fund 1", KindId: k.Id}))
	must(e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Id: k.Id, Name: "Zeta fund"}))
	if _, ids = e.kindList(); ids["Zeta fund"] != k.Id || len(ids) != 8 {
		t.Fatalf("not renamed: %v", ids)
	}
	if got := must(e.dict.GetCounterparty(e.ctx, &ledgerv1.GetCounterpartyRequest{Id: cp.Id})).KindId; got != k.Id {
		t.Fatalf("counterparty kind_id %d", got)
	}
	_, err := e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Id: 999, Name: "X"})
	wantErr(t, err, "NOT_FOUND")
	_, err = e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Id: k.Id, Name: "bank"})
	wantErr(t, err, "CONFLICT")
	// смена регистра собственного наименования допустима
	must(e.dict.UpdateCounterpartyKind(e.ctx, &ledgerv1.UpdateCounterpartyKindRequest{Id: k.Id, Name: "ZETA FUND"}))

	// фильтр контрагентов по виду
	if r := must(e.dict.ListCounterparties(e.ctx, &ledgerv1.ListCounterpartiesRequest{KindId: k.Id})).Items; len(r) != 1 {
		t.Fatalf("filter by kind: %d", len(r))
	}

	// использованный вид удалить нельзя, после освобождения — можно
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Id: k.Id})
	wantErr(t, err, "CONFLICT")
	other := ids["Other"]
	must(e.dict.UpdateCounterparty(e.ctx, &ledgerv1.UpdateCounterpartyRequest{Id: cp.Id, KindId: &other}))
	must(e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Id: k.Id}))
	if list, _ = e.kindList(); len(list) != 7 {
		t.Fatalf("after delete: %v", list)
	}
	_, err = e.dict.DeleteCounterpartyKind(e.ctx, &ledgerv1.DeleteCounterpartyKindRequest{Id: k.Id})
	wantErr(t, err, "NOT_FOUND")
	// id удалённого вида не переиспользуется (AUTOINCREMENT)
	if n := must(e.dict.CreateCounterpartyKind(e.ctx, &ledgerv1.CreateCounterpartyKindRequest{Name: "Next"})); n.Id != 9 {
		t.Fatalf("id reused: %d", n.Id)
	}
	// контрагента с несуществующим видом создать нельзя
	_, err = e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "F2", Name: "F2", KindId: k.Id})
	wantErr(t, err, "VALIDATION")
}
