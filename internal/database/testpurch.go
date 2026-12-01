package database

import (
	"context"
	"fmt"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Коды группы услуг и ключи услуги тестовых закупок и продаж.
const (
	tdGroupServices = "SERVICES"
	tdServiceKey    = "testdata.purch_item_delivery"
)

// Ключи номенклатуры, уже созданной seedTestInvent.
const (
	tdNotebookKey = "testdata.invent_item_notebook"
	tdFlourKey    = "testdata.invent_item_flour"
	tdCementKey   = "testdata.invent_item_cement"
)

// tdDocLine - строка тестовой закупки или продажи: ключ названия номенклатуры, количество и сумма в целых единицах
// (единицы измерения и валюты счета шапки).
type tdDocLine struct {
	itemKey    string
	qty, units int64
}

// tdDoc - тестовая закупка или продажа: момент, ключ примечания, счет шапки (путь слагов), сумма
// в валюте склада в целых единицах валюты БД (0 - вычисляется: валюта шапки совпадает с валютой склада), строки и
// признак разноски.
type tdDoc struct {
	month, day, hour, minute int
	noteKey                  string
	header                   []string
	locationUnits            int64
	lines                    []tdDocLine
	posted                   bool
}

// testPurchases возвращает тестовые закупки на склад MAIN (счет товаров в валюте БД): товары; услуга и материалы,
// сразу списанные в расход; товары со счета в иностранной валюте (суммы строк в ней, сумма в валюте склада - торговые
// проводки); черновик. Дни 23-24 прошлого месяца, моменты различны.
func testPurchases() []tdDoc {
	return []tdDoc{
		{3, 23, 9, 11, "testdata.purch_goods", tdChecking, 0,
			[]tdDocLine{{tdNotebookKey, 20, 40}, {tdFlourKey, 10, 30}}, true},
		{3, 23, 13, 27, "testdata.purch_expensed", tdChecking, 0,
			[]tdDocLine{{tdServiceKey, 1, 25}, {tdCementKey, 30, 60}}, true},
		{3, 24, 10, 43, "testdata.purch_foreign", tdForeignA, 23,
			[]tdDocLine{{tdNotebookKey, 10, 21}}, true},
		{3, 24, 16, 19, "testdata.purch_planned", tdChecking, 0,
			[]tdDocLine{{tdFlourKey, 5, 15}}, false},
	}
}

// testSales возвращает тестовые продажи со склада MAIN: товары (себестоимость вычисляет разноска), услуга, черновик.
// Дни 25-26 прошлого месяца, моменты различны; количества не превышают остатков после поступлений и закупок.
func testSales() []tdDoc {
	return []tdDoc{
		{3, 25, 11, 37, "testdata.sales_goods", tdChecking, 0,
			[]tdDocLine{{tdNotebookKey, 30, 90}, {tdFlourKey, 8, 32}}, true},
		{3, 25, 15, 3, "testdata.sales_service", tdChecking, 0,
			[]tdDocLine{{tdServiceKey, 1, 50}}, true},
		{3, 26, 12, 49, "testdata.sales_planned", tdChecking, 0,
			[]tdDocLine{{tdFlourKey, 4, 16}}, false},
	}
}

// seedTestPurchSales настраивает группы (счет расходов, признак «сразу в расход» у материалов, группа услуг), создает
// услугу и тестовые закупки и продажи через сервис: каждая сохраняется CreatePurchTable/CreateSalesTable, разнесенные
// разносятся PostPurchTable/PostSalesTable. Любое нарушение или ошибка прерывает создание.
func seedTestPurchSales(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	analyticSets map[string]ledger.AnalyticSetID, first time.Time, params CreateParams) error {
	refs, err := seedTestPurchRefs(ctx, svc, accounts, params)
	if err != nil {
		return err
	}
	supplier, find := analyticSets[tdFriend], accountsByPath(accounts, params)
	for _, d := range testPurchases() {
		if err = seedTestPurch(ctx, svc, refs, d, supplier, find, first, params); err != nil {
			return err
		}
	}
	return seedTestSales(ctx, svc, refs, supplier, find, first, params)
}

// seedTestPurch создает тестовую закупку d на склад MAIN с набором аналитик поставщика supplier через
// CreatePurchTable и, если она разнесенная, разносит ее (PostPurchTable).
func seedTestPurch(ctx context.Context, svc *Service, refs tdPurchRefs, d tdDoc, supplier ledger.AnalyticSetID,
	find func([]string) (tdAccount, error), first time.Time, params CreateParams) error {
	in := ledger.PurchInput{DateTime: FormatDateTime(tdMoment(first, d.month, d.day, d.hour, d.minute)),
		Note: i18n.T(params.Language, d.noteKey), AnalyticSetID: supplier, LocationID: refs.locations[ledger.DefaultLocationCode]}
	denom, err := d.header0(find, params, &in.AccountID, &in.LocationAmount)
	if err != nil {
		return err
	}
	for _, l := range d.lines {
		// Как интерфейс: признак «сразу в расход» новой строки берется из значений по умолчанию группы номенклатуры.
		defaults, derr := svc.ResolvePurchDefaults(ctx, []ledger.ItemID{refs.items[l.itemKey]})
		if derr != nil {
			return fmt.Errorf("resolve defaults of test purchase %s: %w", d.noteKey, derr)
		}
		in.Lines = append(in.Lines, ledger.PurchLineInput{ItemID: refs.items[l.itemKey],
			Qty: ledger.Quantity(l.qty * int64(refs.itemDenom[l.itemKey])), Amount: ledger.Amount(l.units * int64(denom)),
			Expensed: defaults.Items[0].ExpenseOnPurchase})
	}
	saved, vs, err := svc.CreatePurchTable(ctx, in)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test purchase "+d.noteKey, vs, err)
	}
	if !d.posted {
		return nil
	}
	if _, vs, err = svc.PostPurchTable(ctx, saved.ID); err != nil || len(vs) > 0 {
		return seedFailure("post test purchase "+d.noteKey, vs, err)
	}
	return nil
}

// seedTestSales создает тестовые продажи с набором аналитик покупателя buyer и разносит проведенные.
func seedTestSales(ctx context.Context, svc *Service, refs tdPurchRefs,
	buyer ledger.AnalyticSetID, find func([]string) (tdAccount, error), first time.Time, params CreateParams) error {
	for _, d := range testSales() {
		if err := seedTestSale(ctx, svc, refs, d, buyer, find, first, params); err != nil {
			return err
		}
	}
	return nil
}

// seedTestSale создает тестовую продажу d со склада MAIN с набором аналитик покупателя buyer через CreateSalesTable и,
// если она разнесенная, разносит ее (PostSalesTable).
func seedTestSale(ctx context.Context, svc *Service, refs tdPurchRefs, d tdDoc, buyer ledger.AnalyticSetID,
	find func([]string) (tdAccount, error), first time.Time, params CreateParams) error {
	in := ledger.SalesInput{DateTime: FormatDateTime(tdMoment(first, d.month, d.day, d.hour, d.minute)),
		Note: i18n.T(params.Language, d.noteKey), AnalyticSetID: buyer, LocationID: refs.locations[ledger.DefaultLocationCode]}
	denom, err := d.header0(find, params, &in.AccountID, &in.LocationAmount)
	if err != nil {
		return err
	}
	for _, l := range d.lines {
		in.Lines = append(in.Lines, ledger.SalesLineInput{ItemID: refs.items[l.itemKey],
			Qty:    ledger.Quantity(l.qty * int64(refs.itemDenom[l.itemKey])),
			Amount: ledger.Amount(l.units * int64(denom))})
	}
	saved, vs, err := svc.CreateSalesTable(ctx, in)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test sale "+d.noteKey, vs, err)
	}
	if !d.posted {
		return nil
	}
	if _, vs, err = svc.PostSalesTable(ctx, saved.ID); err != nil || len(vs) > 0 {
		return seedFailure("post test sale "+d.noteKey, vs, err)
	}
	return nil
}

// accountsByPath возвращает функцию поиска счета тестового плана по пути слагов.
func accountsByPath(accounts map[string]tdAccount, params CreateParams) func([]string) (tdAccount, error) {
	return func(path []string) (tdAccount, error) {
		acc, ok := accounts[accountFullCode(params, path)]
		if !ok {
			return tdAccount{}, fmt.Errorf("seed test purchases: account %q not found", accountFullCode(params, path))
		}
		return acc, nil
	}
}

// header0 задает счет шапки документа и сумму в валюте склада: пустой путь - счет не задан (суммы в валюте БД),
// иначе счет по пути; сумма в валюте склада - в целых единицах валюты БД (0 - вычисляется). Возвращает
// делитель валюты шапки (для сумм строк).
func (d tdDoc) header0(find func([]string) (tdAccount, error), params CreateParams, account *ledger.AccountID,
	locationAmount *ledger.Amount) (ledger.Denom, error) {
	*locationAmount = ledger.Amount(d.locationUnits * int64(params.Currency.Denom))
	if d.header == nil {
		return params.Currency.Denom, nil
	}
	acc, err := find(d.header)
	if err != nil {
		return 0, err
	}
	*account = acc.id
	return acc.denom, nil
}

// tdPurchRefs - справочники тестовых закупок и продаж: номенклатура с делителем единицы и места хранения.
type tdPurchRefs = tdInventRefs

// seedTestPurchRefs задает группе материалов признак «сразу в расход» и счет расходов, группе товаров - счета расходов и
// дохода, создает группу услуг со счетами расходов и дохода и услугу в ней; возвращает справочники (номенклатура и
// места хранения читаются из БД).
func seedTestPurchRefs(ctx context.Context, svc *Service, accounts map[string]tdAccount, params CreateParams) (tdPurchRefs, error) {
	refs := tdPurchRefs{items: map[string]ledger.ItemID{}, itemDenom: map[string]ledger.Denom{},
		locations: map[string]ledger.LocationID{}}
	expense, err := testAccountID(accounts, params, tdTransport)
	if err != nil {
		return refs, err
	}
	income, err := testAccountID(accounts, params, tdSalary)
	if err != nil {
		return refs, err
	}
	groups, err := svc.ListItemGroups(ctx)
	if err != nil {
		return refs, err
	}
	if err = seedTestGroupExpenses(ctx, svc, groups, expense, income); err != nil {
		return refs, err
	}
	services, vs, err := svc.CreateItemGroup(ctx, ledger.ItemGroupInput{Code: tdGroupServices,
		Name: i18n.T(params.Language, "testdata.purch_group_services"), ExpenseAccount: expense, IncomeAccount: income, CostAccount: expense})
	if err != nil || len(vs) > 0 {
		return refs, seedFailure("seed test services group", vs, err)
	}
	units, err := svc.ListUnits(ctx)
	if err != nil {
		return refs, err
	}
	unitByCode := map[string]ledger.Unit{}
	for _, u := range units {
		unitByCode[u.Code] = u
	}
	service, vs, err := svc.CreateItem(ctx, ledger.ItemInput{Group: services.ID, Name: i18n.T(params.Language, tdServiceKey),
		Type: ledger.ItemTypeService, Unit: unitByCode["pcs"].ID})
	if err != nil || len(vs) > 0 {
		return refs, seedFailure("seed test service item", vs, err)
	}
	refs.items[tdServiceKey], refs.itemDenom[tdServiceKey] = service.ID, unitByCode["pcs"].Denom
	return refs, loadTestPurchRefs(ctx, svc, refs, params, tdNotebookKey, tdFlourKey, tdCementKey)
}

// loadTestPurchRefs читает из БД номенклатуру с ключами названий keys и места хранения тестовых документов в refs.
func loadTestPurchRefs(ctx context.Context, svc *Service, refs tdPurchRefs, params CreateParams, keys ...string) error {
	items, err := svc.ListItems(ctx, ledger.ItemFilter{})
	if err != nil {
		return err
	}
	for _, key := range keys {
		name := i18n.T(params.Language, key)
		for _, it := range items {
			if it.Name == name {
				refs.items[key], refs.itemDenom[key] = it.ID, it.Unit.Denom
			}
		}
		if _, ok := refs.items[key]; !ok {
			return fmt.Errorf("seed test purchases: item %q not found", key)
		}
	}
	locs, err := svc.ListLocations(ctx)
	if err != nil {
		return err
	}
	for _, l := range locs {
		refs.locations[l.Code] = l.ID
	}
	return nil
}

// seedTestGroupExpenses задает группам товаров и материалов счет расходов, группе материалов - еще и признак «сразу в
// расход» (материалы списываются при закупке), группе товаров - счет дохода (подставляется в строки продаж); счет
// себестоимости продаж задается всем этим группам тем же счетом расходов.
func seedTestGroupExpenses(ctx context.Context, svc *Service, groups []ledger.ItemGroup, expense, income ledger.AccountID) error {
	for _, g := range groups {
		in := ledger.ItemGroupInput{Parent: g.ParentID, Code: g.Code, Name: g.Name,
			ExpenseAccount: expense, CostAccount: expense}
		switch string(g.Code) {
		case tdGroupMaterials:
			in.ExpenseOnPurchase = ledger.ExpenseYes
		case tdGroupGoods:
			in.IncomeAccount = income
		default:
			continue
		}
		if _, vs, err := svc.UpdateItemGroup(ctx, g.ID, in); err != nil || len(vs) > 0 {
			return seedFailure("seed test group expense "+string(g.Code), vs, err)
		}
	}
	return nil
}
