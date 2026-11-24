package database

import (
	"context"
	"fmt"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Пути счетов запасов тестового плана (ledger.TestChart): товары и материалы.
var (
	tdGoods     = []string{slugAssets, "goods"}
	tdMaterials = []string{slugAssets, "materials"}
)

// Коды групп и номенклатуры тестовых складских данных (названия - по ключам testdata.invent_*).
const (
	tdGroupGoods     = "GOODS"
	tdGroupMaterials = "MATERIALS"
	tdLocationSecond = "WAREHOUSE_2"
)

// tdInventItem - тестовая номенклатура: ключ названия, группа (код), код единицы измерения.
type tdInventItem struct {
	nameKey, group, unit string
}

// testInventItems возвращает тестовую номенклатуру: блокнот (шт.) и мука (кг) в группе товаров, цемент (кг) в
// группе материалов.
func testInventItems() []tdInventItem {
	return []tdInventItem{
		{"testdata.invent_item_notebook", tdGroupGoods, "pcs"},
		{"testdata.invent_item_flour", tdGroupGoods, "kg"},
		{"testdata.invent_item_cement", tdGroupMaterials, "kg"},
	}
}

// tdInventLine - строка тестового журнала: ключ названия номенклатуры, количество (со знаком) в целых единицах
// ее единицы измерения и сумма в целых единицах валюты счета строки (счет - по умолчанию от группы).
type tdInventLine struct {
	itemKey string
	qty     int64
	units   int64
}

// tdInvent - тестовый складской журнал: момент (как у tdBatch), тип операции, ключ примечания, контрагент (полный
// код; пусто - без контрагента), коды мест хранения, счета from и to (пусто - не задан, у поступления и списания
// парный счет подставляется от контрагента), сумма шапки в целых единицах валюты парного счета (0 - вычисляется),
// строки и признак разноски.
type tdInvent struct {
	month, day, hour, minute int
	op                       ledger.InventOperationID
	noteKey                  string
	counterparty             string
	fromLoc, toLoc           string
	from, to                 []string
	sumUnits                 int64
	lines                    []tdInventLine
	posted                   bool
}

// testInvents возвращает тестовые складские журналы в хронологическом порядке: два поступления (в валюте базы и
// со счета в иностранной валюте - с торговыми проводками и курсом), перемещение на второй склад, списание и
// корректировка (излишек и недостача), все разнесены; затем черновики перемещения, списания и корректировки.
// Все дни не позже 28-го, моменты различны и не совпадают с моментами тестовых операций, обменов и курсов.
// Остатки номенклатуры остаются неотрицательными при каждой разноске: сначала поступления, затем расход.
func testInvents() []tdInvent {
	const (
		notebook = "testdata.invent_item_notebook"
		flour    = "testdata.invent_item_flour"
		cement   = "testdata.invent_item_cement"
	)
	main := ledger.DefaultLocationCode
	return []tdInvent{
		{3, 6, 11, 7, ledger.InventIncomeOperation, "testdata.invent_income", tdFriend, "", main, nil, nil, 0,
			[]tdInventLine{{notebook, 100, 200}, {flour, 50, 150}, {cement, 200, 400}}, true},
		{3, 7, 11, 13, ledger.InventIncomeOperation, "testdata.invent_income_foreign", "", "", main, tdForeignA, nil, 120,
			[]tdInventLine{{notebook, 50, 100}, {flour, 25, 50}}, true},
		{3, 11, 14, 21, ledger.InventTransferOperation, "testdata.invent_transfer", "", main, tdLocationSecond, tdGoods, tdGoods, 0,
			[]tdInventLine{{notebook, 40, 80}}, true},
		{3, 13, 9, 17, ledger.InventWriteoffOperation, "testdata.invent_writeoff", tdFriend, main, "", nil, nil, 0,
			[]tdInventLine{{notebook, 3, 6}, {flour, 5, 15}}, true},
		{3, 17, 17, 33, ledger.InventCorrectionOperation, "testdata.invent_correction", "", main, "", tdInterest, tdFood, 0,
			[]tdInventLine{{notebook, 5, 10}, {flour, -2, -6}}, true},
		{3, 20, 10, 41, ledger.InventTransferOperation, "testdata.invent_transfer_planned", "", main, tdLocationSecond, tdGoods, tdGoods, 0,
			[]tdInventLine{{flour, 10, 30}}, false},
		{3, 21, 11, 29, ledger.InventWriteoffOperation, "testdata.invent_writeoff_planned", tdFriend, main, "", nil, nil, 0,
			[]tdInventLine{{cement, 20, 40}}, false},
		{3, 22, 15, 53, ledger.InventCorrectionOperation, "testdata.invent_correction_planned", "", main, "", tdInterest, tdFood, 0,
			[]tdInventLine{{cement, 10, 20}}, false},
	}
}

// tdInventRefs - справочники тестовых журналов: номенклатура и делитель ее единицы измерения (по ключу названия),
// места хранения (по коду).
type tdInventRefs struct {
	items     map[string]ledger.ItemID
	itemDenom map[string]ledger.Denom
	locations map[string]ledger.LocationID
}

// seedTestInvent добавляет справочники склада (счета учета контрагента и групп, группы, номенклатура, второе место
// хранения) и тестовые складские журналы: каждый создается через CreateInventJournal, разнесенные - разносятся
// через PostInventJournal (операция главной книги, остатки и курс - как в рабочем коде). Любое нарушение или
// ошибка прерывает создание.
func seedTestInvent(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	counterparties map[string]ledger.CounterpartyID, first time.Time, params CreateParams) error {
	refs, err := seedTestInventRefs(ctx, svc, accounts, counterparties, params)
	if err != nil {
		return err
	}
	for _, j := range testInvents() {
		in, ierr := j.input(refs, accounts, counterparties, first, params)
		if ierr != nil {
			return ierr
		}
		saved, vs, cerr := svc.CreateInventJournal(ctx, in)
		if cerr != nil || len(vs) > 0 {
			return seedFailure("seed test invent journal "+j.noteKey, vs, cerr)
		}
		if !j.posted {
			continue
		}
		if _, vs, cerr = svc.PostInventJournal(ctx, saved.ID); cerr != nil || len(vs) > 0 {
			return seedFailure("post test invent journal "+j.noteKey, vs, cerr)
		}
	}
	return nil
}

// seedFailure возвращает ошибку создания тестовой записи: техническую (с обертыванием) или первое нарушение.
func seedFailure(what string, vs []ledger.Violation, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return fmt.Errorf("%s: violation %s", what, vs[0].Message)
}

// testAccountID возвращает id счета тестового плана по пути слагов.
func testAccountID(accounts map[string]tdAccount, params CreateParams, path []string) (ledger.AccountID, error) {
	code := accountFullCode(params, path)
	acc, ok := accounts[code]
	if !ok {
		return 0, fmt.Errorf("seed test invent: account %q not found", code)
	}
	return acc.id, nil
}

// seedTestInventRefs задает счета контрагента-поставщика (источник поступлений - расчетный счет, счет списания -
// питание), создает группы со счетами учета по умолчанию, номенклатуру и второе место хранения.
func seedTestInventRefs(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	counterparties map[string]ledger.CounterpartyID, params CreateParams) (tdInventRefs, error) {
	lang := params.Language
	refs := tdInventRefs{items: map[string]ledger.ItemID{}, itemDenom: map[string]ledger.Denom{},
		locations: map[string]ledger.LocationID{}}
	income, err := testAccountID(accounts, params, tdChecking)
	if err != nil {
		return refs, err
	}
	writeoff, err := testAccountID(accounts, params, tdFood)
	if err != nil {
		return refs, err
	}
	if err = setTestSupplierAccounts(ctx, svc, counterparties[tdFriend], income, writeoff); err != nil {
		return refs, err
	}
	groups := map[string]ledger.ItemGroupID{}
	for _, g := range []struct {
		code, nameKey string
		account       []string
	}{{tdGroupGoods, "testdata.invent_group_goods", tdGoods},
		{tdGroupMaterials, "testdata.invent_group_materials", tdMaterials}} {
		acc, aerr := testAccountID(accounts, params, g.account)
		if aerr != nil {
			return refs, aerr
		}
		created, vs, cerr := svc.CreateItemGroup(ctx, ledger.ItemGroupInput{Code: ledger.ItemGroupCode(g.code),
			Name: i18n.T(lang, g.nameKey), DefaultAccount: acc})
		if cerr != nil || len(vs) > 0 {
			return refs, seedFailure("seed test item group "+g.code, vs, cerr)
		}
		groups[g.code] = created.ID
	}
	units, err := svc.ListUnits(ctx)
	if err != nil {
		return refs, err
	}
	unitByCode := map[string]ledger.Unit{}
	for _, u := range units {
		unitByCode[u.Code] = u
	}
	for _, it := range testInventItems() {
		created, vs, cerr := svc.CreateItem(ctx, ledger.ItemInput{Group: groups[it.group], Name: i18n.T(lang, it.nameKey),
			Type: ledger.ItemTypeItem, Unit: unitByCode[it.unit].ID})
		if cerr != nil || len(vs) > 0 {
			return refs, seedFailure("seed test item "+it.nameKey, vs, cerr)
		}
		refs.items[it.nameKey], refs.itemDenom[it.nameKey] = created.ID, unitByCode[it.unit].Denom
	}
	return refs, seedTestLocations(ctx, svc, params, &refs)
}

// seedTestLocations читает место хранения по умолчанию и создает второе.
func seedTestLocations(ctx context.Context, svc *Service, params CreateParams, refs *tdInventRefs) error {
	locs, err := svc.ListLocations(ctx)
	if err != nil {
		return err
	}
	for _, l := range locs {
		refs.locations[l.Code] = l.ID
	}
	created, vs, err := svc.CreateLocation(ctx, ledger.LocationInput{Code: tdLocationSecond,
		Name: i18n.T(params.Language, "testdata.invent_location_second")})
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test location "+tdLocationSecond, vs, err)
	}
	refs.locations[tdLocationSecond] = created.ID
	return nil
}

// setTestSupplierAccounts задает контрагенту счета источника поступлений и списания, сохраняя остальные значения.
func setTestSupplierAccounts(ctx context.Context, svc *Service, id ledger.CounterpartyID, income, writeoff ledger.AccountID) error {
	list, err := svc.ListCounterparties(ctx)
	if err != nil {
		return err
	}
	for _, c := range list {
		if c.ID != id {
			continue
		}
		_, vs, uerr := svc.UpdateCounterparty(ctx, id, ledger.CounterpartyInput{Parent: c.ParentID, Code: c.Code,
			Name: c.Name, IncomeAccount: income, WriteoffAccount: writeoff})
		if uerr != nil || len(vs) > 0 {
			return seedFailure("seed test supplier accounts", vs, uerr)
		}
		return nil
	}
	return fmt.Errorf("seed test invent: counterparty %d not found", id)
}

// input строит значения журнала для сохранения: количества и суммы переводятся в минимальные единицы.
func (j tdInvent) input(refs tdInventRefs, accounts map[string]tdAccount, counterparties map[string]ledger.CounterpartyID,
	first time.Time, params CreateParams) (ledger.InventInput, error) {
	in := ledger.InventInput{DateTime: FormatDateTime(tdMoment(first, j.month, j.day, j.hour, j.minute)),
		Note: i18n.T(params.Language, j.noteKey), OperationID: j.op}
	if j.counterparty != "" {
		in.CounterpartyID = counterparties[j.counterparty]
	}
	in.FromLocationID, in.ToLocationID = refs.locations[j.fromLoc], refs.locations[j.toLoc]
	// Парный счет определяет валюту суммы шапки (у корректировки и перемещения сумма вычисляется).
	var pair tdAccount
	for _, side := range []struct {
		path []string
		dst  *ledger.AccountID
	}{{j.from, &in.FromAccountID}, {j.to, &in.ToAccountID}} {
		if side.path == nil {
			continue
		}
		acc, ok := accounts[accountFullCode(params, side.path)]
		if !ok {
			return in, fmt.Errorf("seed test invent %q: account %q not found", j.noteKey, accountFullCode(params, side.path))
		}
		*side.dst = acc.id
		if acc.id == in.PairAccountID() {
			pair = acc
		}
	}
	if j.sumUnits != 0 {
		in.AmountSum = ledger.Amount(j.sumUnits * int64(pair.denom))
	}
	denom := params.Currency.Denom
	for _, l := range j.lines {
		item, ok := refs.items[l.itemKey]
		if !ok {
			return in, fmt.Errorf("seed test invent %q: item %q not found", j.noteKey, l.itemKey)
		}
		in.Lines = append(in.Lines, ledger.InventLineInput{ItemID: item,
			Qty: ledger.Quantity(l.qty * int64(refs.itemDenom[l.itemKey])), Amount: ledger.Amount(l.units * int64(denom))})
	}
	return in, nil
}
