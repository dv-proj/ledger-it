package server_test

import (
	"fmt"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

func TestSeparatorRules(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	for _, bad := range []string{"|", " ", "ab", "", "\t"} {
		_, err := e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: bad})
		wantErr(t, err, "INVALID_SEPARATOR")
	}
	// символ встречается в кодах счетов (REVAL_LOSS) и в шаблонах (Warehouse_{code})
	_, err := e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: "_"})
	wantErr(t, err, "INVALID_SEPARATOR")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "base_commodity_id", Value: "5"})
	wantErr(t, err, "IMMUTABLE")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "initialized_at", Value: "20260101000000"})
	wantErr(t, err, "IMMUTABLE")
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "no_such_key", Value: "x"})
	wantErr(t, err, "NOT_FOUND")

	food := e.byCode("EXPENSE|CONSUMPTION|FOOD")
	must(e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: "/"}))
	f2 := must(e.acc.Get(e.ctx, &ledgerv1.IdRequest{Id: food.Id}))
	if f2.DisplayCode != "EXPENSE/CONSUMPTION/FOOD" || f2.FullCode != "EXPENSE|CONSUMPTION|FOOD" {
		t.Errorf("after separator change: %+v", f2)
	}
	if g := must(e.acc.GetByFullCode(e.ctx, &ledgerv1.GetAccountByFullCodeRequest{FullCode: "EXPENSE/CONSUMPTION/FOOD"})); g.Id != food.Id {
		t.Error("GetByFullCode with new separator")
	}
	// код с новым разделителем теперь недопустим, со старым — допустим
	_, err = e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "A/B", Name: "x", Type: "asset", Role: "cash", CommodityId: 1})
	wantErr(t, err, "INVALID_CODE")
	must(e.acc.Create(e.ctx, &ledgerv1.CreateAccountRequest{ParentId: e.byCode("ASSET|MONEY").Id, Code: "A:B", Name: "x", Type: "asset", Role: "cash", CommodityId: 1}))
	// символ встречается в коде счёта: "/" нельзя поставить, если есть такой код
	_, err = e.set.Set(e.ctx, &ledgerv1.SetSettingRequest{Key: "account_separator", Value: ":"})
	wantErr(t, err, "INVALID_SEPARATOR") // "A:B" уже существует
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Errorf("integrity: %v", v.Issues)
	}
}

func TestAccountTemplates(t *testing.T) {
	e := newEnv(t)
	e.initRUB()
	home := must(e.dict.CreateWarehouse(e.ctx, &ledgerv1.CreateWarehouseRequest{Code: "HOME", Name: "Дом"}))
	coffee := must(e.dict.CreateCommodity(e.ctx, &ledgerv1.CreateCommodityRequest{Code: "COFFEE", Name: "Кофе в зёрнах", Kind: "goods", Unit: "г"}))
	ivan := must(e.dict.CreateCounterparty(e.ctx, &ledgerv1.CreateCounterpartyRequest{Code: "IVAN", Name: "Иван", KindId: 4}))

	if l := must(e.set.ListAccountTemplates(e.ctx, &ledgerv1.Empty{})); len(l.Items) != 3 || l.Items[0].PurposeKind != "warehouse" ||
		l.Items[0].GroupCodeTemplate != "Warehouse_{code}" || l.Items[1].GroupCodeTemplate != "" || l.Items[1].ParentSystemCode != "group_receivable" {
		t.Errorf("templates: %+v", l.Items)
	}
	p := must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: home.Id, CommodityId: coffee.Id}))
	if p.GroupCode != "Warehouse_HOME" || p.GroupName != "Дом" || p.ItemCode != "COFFEE" || p.ItemName != "Кофе в зёрнах" {
		t.Errorf("preview warehouse: %+v", p)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "debtor", PurposeId: ivan.Id, CommodityId: 1}))
	if p.GroupCode != "" || p.GroupName != "" || p.ItemCode != fmt.Sprintf("Debts_%d_RUB", ivan.Id) || p.ItemName != "Иван (RUB)" {
		t.Errorf("preview debtor: %+v", p)
	}
	_, err := e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: 99, CommodityId: 1})
	wantErr(t, err, "VALIDATION")
	_, err = e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "nope", PurposeId: 1, CommodityId: 1})
	wantErr(t, err, "NOT_FOUND")

	// недопустимые шаблоны: '|', текущий разделитель, неизвестная подстановка, синтаксис, подстановка листа в группе
	for _, bad := range []*ledgerv1.SetAccountTemplatesRequest{
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("a|{code}")},
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("a:{code}")},
		{PurposeKind: "warehouse", ItemNameTemplate: ptr("{unknown}")},
		{PurposeKind: "warehouse", ItemNameTemplate: ptr("{code")},
		{PurposeKind: "warehouse", GroupCodeTemplate: ptr("{commodity_code}"), GroupNameTemplate: ptr("x")},
		{PurposeKind: "debtor", GroupCodeTemplate: ptr("G_{code}")}, // у debtor имени группы нет
		{PurposeKind: "warehouse", ItemCodeTemplate: ptr("")},
	} {
		_, err := e.set.SetAccountTemplates(e.ctx, bad)
		wantErr(t, err, "VALIDATION")
	}
	// допустимое обновление: частичное; существующие данные не меняются
	u := must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "debtor", ItemCodeTemplate: ptr("{{D}}_{id}_{commodity_code}")}))
	if u.ItemCodeTemplate != "{{D}}_{id}_{commodity_code}" || u.ItemNameTemplate != "{name} ({commodity_code})" {
		t.Errorf("partial update: %+v", u)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "debtor", PurposeId: ivan.Id, CommodityId: 1}))
	if p.ItemCode != fmt.Sprintf("{D}_%d_RUB", ivan.Id) {
		t.Errorf("escaped braces: %q", p.ItemCode)
	}
	// обнуление шаблонов группы: группа не создаётся
	c := must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ClearGroupTemplates: true}))
	if c.GroupCodeTemplate != "" || c.GroupNameTemplate != "" {
		t.Errorf("clear: %+v", c)
	}
	p = must(e.set.PreviewAccountCode(e.ctx, &ledgerv1.PreviewAccountCodeRequest{PurposeKind: "warehouse", PurposeId: home.Id, CommodityId: coffee.Id}))
	if p.GroupCode != "" || p.ItemCode != "COFFEE" {
		t.Errorf("preview without group: %+v", p)
	}
	_, err = e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", ClearGroupTemplates: true, GroupCodeTemplate: ptr("x")})
	wantErr(t, err, "VALIDATION")
	_, err = e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "nope"})
	wantErr(t, err, "NOT_FOUND")
	// вернуть группу
	must(e.set.SetAccountTemplates(e.ctx, &ledgerv1.SetAccountTemplatesRequest{PurposeKind: "warehouse", GroupCodeTemplate: ptr("Warehouse_{code}"), GroupNameTemplate: ptr("{name}")}))
}
