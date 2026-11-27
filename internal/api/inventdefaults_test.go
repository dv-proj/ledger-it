package api

import (
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// accountRefJSON - краткие сведения о счете в ответах API.
type accountRefJSON struct {
	ID       int64  `json:"id,string"`
	FullCode string `json:"full_code"`
	Name     string `json:"name"`
}

// Счет источника поступлений контрагента: вход переводится в домен, собственное и действующее значения - в ответ.
func TestCounterpartyIncomeAccountConversion(t *testing.T) {
	env := newCounterpartyEnv(t)
	own := ledger.AccountRef{ID: 7, FullCode: "A~B", Name: "Bank"}
	eff := ledger.AccountRef{ID: 5, FullCode: "A", Name: "Assets"}
	env.shell.ListCounterpartiesMock.Expect(minimock.AnyContext).Return([]ledger.Counterparty{
		{CounterpartyRow: ledger.CounterpartyRow{ID: 1, Code: "P", FullCode: "P", Name: "Payer", IncomeAccount: own, IncomeAccountEffective: own}},
		{CounterpartyRow: ledger.CounterpartyRow{ID: 2, Level: 1, Code: "C", FullCode: "P~C", Name: "Child", IncomeAccountEffective: eff}, ParentID: 1},
		{CounterpartyRow: ledger.CounterpartyRow{ID: 3, Code: "N", FullCode: "N", Name: "None"}},
	}, nil)
	var list struct {
		Counterparties []struct {
			IncomeAccount          accountRefJSON `json:"income_account"`
			IncomeAccountEffective accountRefJSON `json:"income_account_effective"`
		} `json:"counterparties"`
	}
	decodeResult(t, env.call(ledgerpb.CounterpartyServiceListCounterpartiesMethod, `{}`), &list)
	got := list.Counterparties
	if len(got) != 3 || got[0].IncomeAccount != (accountRefJSON{7, "A~B", "Bank"}) || got[0].IncomeAccountEffective != got[0].IncomeAccount ||
		got[1].IncomeAccount.ID != 0 || got[1].IncomeAccountEffective != (accountRefJSON{5, "A", "Assets"}) ||
		got[2].IncomeAccount.ID != 0 || got[2].IncomeAccountEffective.ID != 0 {
		t.Errorf("list = %+v", got)
	}

	env.shell.CreateCounterpartyMock.Expect(minimock.AnyContext, ledger.CounterpartyInput{Code: "L", Name: "Landlord", IncomeAccount: 7}).
		Return(ledger.Counterparty{CounterpartyRow: ledger.CounterpartyRow{ID: 9, Code: "L", FullCode: "L", IncomeAccount: own, IncomeAccountEffective: own}}, nil, nil)
	res := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod,
		`{"code":"L","name":"Landlord","income_account_id":7}`))
	if res.Counterparty == nil || res.Counterparty.ID != 9 {
		t.Errorf("created = %+v", res)
	}

	env.shell.UpdateCounterpartyMock.Expect(minimock.AnyContext, 9, ledger.CounterpartyInput{Code: "L", Name: "Landlord", IncomeAccount: 8}).
		Return(ledger.Counterparty{}, []ledger.Violation{ledger.CounterpartyIncomeAccountUnknown(8), ledger.CounterpartyIncomeAccountInvalid(8)}, nil)
	res = decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod,
		`{"id":9,"counterparty":{"code":"L","name":"Landlord","income_account_id":8}}`))
	if res.Counterparty != nil || len(res.Violations) != 2 || res.Violations[0].Field != "income_account_id" ||
		res.Violations[0].Key != "error.counterparty_income_account_unknown" || res.Violations[0].Params["id"] != "8" ||
		res.Violations[1].Field != "income_account_id" || res.Violations[1].Key != "error.counterparty_income_account_invalid" {
		t.Errorf("violations = %+v", res.Violations)
	}
}

// Счет учета по умолчанию группы номенклатуры: то же для групп.
func TestItemGroupDefaultAccountConversion(t *testing.T) {
	env, sh := newItemGroupEnv(t)
	own := ledger.AccountRef{ID: 7, FullCode: "A~B", Name: "Bank"}
	eff := ledger.AccountRef{ID: 5, FullCode: "A", Name: "Assets"}
	sh.ListItemGroupsMock.Expect(minimock.AnyContext).Return([]ledger.ItemGroup{
		{ItemGroupRow: ledger.ItemGroupRow{ID: 1, Code: "A", FullCode: "A", Name: "Alpha", DefaultAccount: own, DefaultAccountEffective: own}},
		{ItemGroupRow: ledger.ItemGroupRow{ID: 2, Level: 1, Code: "B", FullCode: "A~B", Name: "Beta", DefaultAccountEffective: eff}, ParentID: 1},
		{ItemGroupRow: ledger.ItemGroupRow{ID: 3, Code: "N", FullCode: "N", Name: "None"}},
	}, nil)
	var list struct {
		ItemGroups []struct {
			DefaultAccount          accountRefJSON `json:"default_account"`
			DefaultAccountEffective accountRefJSON `json:"default_account_effective"`
		} `json:"item_groups"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceListItemGroupsMethod, `{}`), &list)
	got := list.ItemGroups
	if len(got) != 3 || got[0].DefaultAccount != (accountRefJSON{7, "A~B", "Bank"}) || got[0].DefaultAccountEffective != got[0].DefaultAccount ||
		got[1].DefaultAccount.ID != 0 || got[1].DefaultAccountEffective != (accountRefJSON{5, "A", "Assets"}) ||
		got[2].DefaultAccount.ID != 0 || got[2].DefaultAccountEffective.ID != 0 {
		t.Errorf("list = %+v", got)
	}

	sh.CreateItemGroupMock.Expect(minimock.AnyContext, ledger.ItemGroupInput{Code: "X", Name: "Ex", DefaultAccount: 7}).
		Return(ledger.ItemGroup{}, []ledger.Violation{ledger.ItemGroupDefaultAccountUnknown(7), ledger.ItemGroupDefaultAccountInvalid(7)}, nil)
	var res struct {
		Violations []struct {
			Field  string            `json:"field"`
			Key    string            `json:"key"`
			Params map[string]string `json:"params"`
		} `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceCreateItemGroupMethod, `{"code":"X","name":"Ex","default_account_id":7}`), &res)
	if len(res.Violations) != 2 || res.Violations[0].Field != "default_account_id" ||
		res.Violations[0].Key != "error.item_group_default_account_unknown" || res.Violations[0].Params["id"] != "7" ||
		res.Violations[1].Key != "error.item_group_default_account_invalid" {
		t.Errorf("violations = %+v", res.Violations)
	}
}

// Нарушения удаления счета с переносом передают параметры (полный код субсчета, документ).
func TestDeleteAccountTransferViolations(t *testing.T) {
	env := newAccountEnv(t)
	env.accounts.DeleteAccountMock.Expect(minimock.AnyContext, 3, 9).Return([]ledger.Violation{
		ledger.AccountDeleteCodeDuplicate("P~C"), ledger.AccountDeleteDocumentInvalid("Exchange 4")}, nil)
	var got struct {
		Violations []struct {
			Field  string            `json:"field"`
			Key    string            `json:"key"`
			Params map[string]string `json:"params"`
		} `json:"violations"`
	}
	decodeResult(t, env.call(ledgerpb.AccountServiceDeleteAccountMethod, `{"id":3,"target_account_id":9}`), &got)
	if len(got.Violations) != 2 || got.Violations[0].Field != "target_account_id" ||
		got.Violations[0].Key != ledger.KeyAccountDeleteCodeDuplicate || got.Violations[0].Params["full_code"] != "P~C" ||
		got.Violations[1].Key != ledger.KeyAccountDeleteDocumentInvalid || got.Violations[1].Params["document"] != "Exchange 4" {
		t.Errorf("violations = %+v", got.Violations)
	}
}

// Признак "сразу в расход" и счет расходов группы: вход переводится в домен (тип значения - перечисление), собственные
// и действующие значения - в ответ.
func TestItemGroupExpenseConversion(t *testing.T) {
	env, sh := newItemGroupEnv(t)
	own := ledger.AccountRef{ID: 7, FullCode: "E~1", Name: "Costs"}
	sh.ListItemGroupsMock.Expect(minimock.AnyContext).Return([]ledger.ItemGroup{
		{ItemGroupRow: ledger.ItemGroupRow{ID: 1, Code: "A", FullCode: "A", Name: "Alpha", ExpenseOnPurchase: ledger.ExpenseYes,
			ExpenseOnPurchaseEffective: true, ExpenseAccount: own, ExpenseAccountEffective: own,
			IncomeAccount: own, IncomeAccountEffective: own, CostAccount: own, CostAccountEffective: own}},
		{ItemGroupRow: ledger.ItemGroupRow{ID: 2, Code: "B", FullCode: "B", Name: "Beta", ExpenseOnPurchase: ledger.ExpenseNo}},
		{ItemGroupRow: ledger.ItemGroupRow{ID: 3, Code: "C", FullCode: "C", Name: "Gamma", ExpenseOnPurchaseEffective: true, ExpenseAccountEffective: own,
			IncomeAccountEffective: own, CostAccountEffective: own}},
	}, nil)
	var list struct {
		ItemGroups []struct {
			ExpenseOnPurchase          string         `json:"expense_on_purchase"`
			ExpenseOnPurchaseEffective bool           `json:"expense_on_purchase_effective"`
			ExpenseAccount             accountRefJSON `json:"expense_account"`
			ExpenseAccountEffective    accountRefJSON `json:"expense_account_effective"`
			IncomeAccount              accountRefJSON `json:"income_account"`
			IncomeAccountEffective     accountRefJSON `json:"income_account_effective"`
			CostAccount                accountRefJSON `json:"cost_account"`
			CostAccountEffective       accountRefJSON `json:"cost_account_effective"`
		} `json:"item_groups"`
	}
	decodeResult(t, env.call(ledgerpb.ItemGroupServiceListItemGroupsMethod, `{}`), &list)
	got := list.ItemGroups
	if len(got) != 3 || got[0].ExpenseOnPurchase != "EXPENSE_ON_PURCHASE_YES" || !got[0].ExpenseOnPurchaseEffective ||
		got[0].ExpenseAccount != (accountRefJSON{7, "E~1", "Costs"}) || got[0].ExpenseAccountEffective != got[0].ExpenseAccount ||
		got[1].ExpenseOnPurchase != "EXPENSE_ON_PURCHASE_NO" || got[1].ExpenseOnPurchaseEffective || got[1].ExpenseAccount.ID != 0 ||
		got[2].ExpenseOnPurchase != "EXPENSE_ON_PURCHASE_UNSPECIFIED" || !got[2].ExpenseOnPurchaseEffective ||
		got[2].ExpenseAccount.ID != 0 || got[2].ExpenseAccountEffective.ID != 7 ||
		got[0].IncomeAccount != (accountRefJSON{7, "E~1", "Costs"}) || got[0].IncomeAccountEffective != got[0].IncomeAccount ||
		got[1].IncomeAccount.ID != 0 || got[2].IncomeAccount.ID != 0 || got[2].IncomeAccountEffective.ID != 7 ||
		got[0].CostAccount != (accountRefJSON{7, "E~1", "Costs"}) || got[0].CostAccountEffective != got[0].CostAccount ||
		got[1].CostAccount.ID != 0 || got[2].CostAccount.ID != 0 || got[2].CostAccountEffective.ID != 7 {
		t.Errorf("list = %+v", got)
	}

	sh.CreateItemGroupMock.Expect(minimock.AnyContext, ledger.ItemGroupInput{Code: "X", Name: "Ex", ExpenseOnPurchase: ledger.ExpenseYes, ExpenseAccount: 7, IncomeAccount: 8, CostAccount: 9}).
		Return(ledger.ItemGroup{}, nil, nil)
	sh.UpdateItemGroupMock.Expect(minimock.AnyContext, 3, ledger.ItemGroupInput{Code: "X", Name: "Ex", ExpenseOnPurchase: ledger.ExpenseNo}).
		Return(ledger.ItemGroup{}, nil, nil)
	for method, body := range map[string]string{
		ledgerpb.ItemGroupServiceCreateItemGroupMethod: `{"code":"X","name":"Ex","expense_on_purchase":"EXPENSE_ON_PURCHASE_YES","expense_account_id":7,"income_account_id":8,"cost_account_id":9}`,
		ledgerpb.ItemGroupServiceUpdateItemGroupMethod: `{"id":3,"item_group":{"code":"X","name":"Ex","expense_on_purchase":"EXPENSE_ON_PURCHASE_NO"}}`,
	} {
		if resp := env.call(method, body); resp.Error != nil {
			t.Errorf("%s: %+v", method, resp.Error)
		}
	}
}
