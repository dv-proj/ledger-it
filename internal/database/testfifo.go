package database

import (
	"context"
	"fmt"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Код группы номенклатуры с оценкой FIFO и ключи названий ее номенклатуры.
const (
	tdGroupFIFO = "FIFO_GOODS"
	tdCoffeeKey = "testdata.fifo_item_coffee"
	tdTeaKey    = "testdata.fifo_item_tea"
)

// Путь счета баланса договора с поставщиком (расчеты с поставщиками).
var tdPayables = []string{slugLiabilities, "payables"}

// tdFIFOStep - шаг тестовых данных FIFO: закупка, продажа или складской журнал (задано ровно одно).
type tdFIFOStep struct {
	purch, sale *tdDoc
	invent      *tdInvent
}

// testFIFOSteps возвращает тестовые документы по номенклатуре FIFO в хронологическом порядке (разноска FIFO проверяет
// хронологию): две закупки по разным ценам и поступление (три партии кофе, две партии чая), продажа (кофе - вся первая
// партия и часть второй, чай - часть первой), перемещение кофе на второй склад (часть второй партии), списание чая
// (остаток первой партии и часть второй), недостача кофе по инвентаризации; затем черновик продажи. Суммы расхода
// журналов не задаются: их вычисляет FIFO. Дни 2-22 и 28 прошлого месяца, моменты различны. Ручные операции с
// партиями (приход в созданную пользователем партию и списание из существующей) добавляет seedTestFIFOGeneral.
func testFIFOSteps() []tdFIFOStep {
	main := ledger.DefaultLocationCode
	return []tdFIFOStep{
		{purch: &tdDoc{3, 2, 10, 17, "testdata.fifo_purch_first", tdChecking, 0,
			[]tdDocLine{{tdCoffeeKey, 10, 100}, {tdTeaKey, 20, 40}}, true}},
		{purch: &tdDoc{3, 9, 11, 23, "testdata.fifo_purch_second", tdChecking, 0,
			[]tdDocLine{{tdCoffeeKey, 10, 120}, {tdTeaKey, 10, 25}}, true}},
		{invent: &tdInvent{3, 12, 12, 37, ledger.InventIncomeOperation, "testdata.fifo_income", tdFriend, "", main, tdChecking, nil, 0,
			[]tdInventLine{{tdCoffeeKey, 5, 65}}, true}},
		{sale: &tdDoc{3, 16, 14, 47, "testdata.fifo_sale", tdChecking, 0,
			[]tdDocLine{{tdCoffeeKey, 12, 216}, {tdTeaKey, 15, 60}}, true}},
		{invent: &tdInvent{3, 19, 9, 53, ledger.InventTransferOperation, "testdata.fifo_transfer", "", main, tdLocationSecond, nil, nil, 0,
			[]tdInventLine{{tdCoffeeKey, 3, 0}}, true}},
		{invent: &tdInvent{3, 21, 16, 7, ledger.InventWriteoffOperation, "testdata.fifo_writeoff", "", main, "", nil, tdFood, 0,
			[]tdInventLine{{tdTeaKey, 7, 0}}, true}},
		{invent: &tdInvent{3, 22, 17, 11, ledger.InventCorrectionOperation, "testdata.fifo_correction", "", main, "", tdInterest, tdFood, 0,
			[]tdInventLine{{tdCoffeeKey, -1, 0}}, true}},
		{sale: &tdDoc{3, 28, 13, 31, "testdata.fifo_sale_planned", tdChecking, 0,
			[]tdDocLine{{tdCoffeeKey, 2, 36}}, false}},
	}
}

// seedTestFIFO создает группу номенклатуры с оценкой FIFO (счета расходов, дохода и себестоимости - как у группы
// товаров) с кофе (кг) и чаем (шт.), документы testFIFOSteps и договор с поставщиком (seedTestVendor), поставка по
// которому дает еще одну партию кофе. Все создается и разносится через сервис; любое нарушение или ошибка прерывает
// создание.
func seedTestFIFO(ctx context.Context, svc *Service, accounts map[string]tdAccount,
	analyticSets map[string]ledger.AnalyticSetID, first time.Time, params CreateParams) error {
	refs, err := seedTestFIFORefs(ctx, svc, accounts, params)
	if err != nil {
		return err
	}
	partner, find := analyticSets[tdFriend], accountsByPath(accounts, params)
	for _, s := range testFIFOSteps() {
		switch {
		case s.purch != nil:
			err = seedTestPurch(ctx, svc, refs, *s.purch, partner, find, first, params)
		case s.sale != nil:
			err = seedTestSale(ctx, svc, refs, *s.sale, partner, find, first, params)
		default:
			err = seedTestInventJournal(ctx, svc, refs, accounts, analyticSets, *s.invent, first, params)
		}
		if err != nil {
			return err
		}
	}
	if err = seedTestVendor(ctx, svc, refs, accounts, partner, first, params); err != nil {
		return err
	}
	return seedTestFIFOGeneral(ctx, svc, refs, accounts, first, params)
}

// seedTestFIFOGeneral добавляет ручные операции главной книги с партиями FIFO: приход 6 кг кофе на 90 в партию, которую
// пользователь создал явно (CreateItemLot для сохраненной операции; строка прихода хранит ее как выбранную), и затем
// списание 1 кг кофе (12) из существующей партии второй закупки. Обе операции проведены; партию в строке задает пользователь,
// проведение строки не меняет. Даты (24 и 25 числа) позже остальных движений кофе.
func seedTestFIFOGeneral(ctx context.Context, svc *Service, refs tdPurchRefs, accounts map[string]tdAccount,
	first time.Time, params CreateParams) error {
	stock, err := testAccountID(accounts, params, tdGoods)
	if err != nil {
		return err
	}
	bank, err := testAccountID(accounts, params, tdChecking)
	if err != nil {
		return err
	}
	expense, err := testAccountID(accounts, params, tdTransport)
	if err != nil {
		return err
	}
	item, main := refs.items[tdCoffeeKey], refs.locations[ledger.DefaultLocationCode]
	denom, kg := int64(params.Currency.Denom), int64(refs.itemDenom[tdCoffeeKey])
	lang := params.Language
	save := func(what string, in ledger.BatchInput) (ledger.Batch, error) {
		b, vs, serr := svc.SaveBatch(ctx, in)
		if serr != nil || len(vs) > 0 {
			return b, seedFailure("seed test "+what, vs, serr)
		}
		return b, nil
	}
	post := func(what string, id ledger.BatchID) error {
		if _, vs, perr := svc.PostBatch(ctx, id); perr != nil || len(vs) > 0 {
			return seedFailure("post test "+what, vs, perr)
		}
		return nil
	}
	stockLine := func(qty, units int64, lot ledger.LotID) ledger.BatchLineInput {
		return ledger.BatchLineInput{AccountID: stock, Amount: ledger.Amount(units * denom), LocationID: main, ItemID: item,
			Qty: ledger.Quantity(qty * kg), LotID: lot}
	}
	// Приход: операция сохраняется, партию создает пользователь, строка прихода сохраняется уже с ней.
	receiptIn := ledger.BatchInput{DateTime: FormatDateTime(tdMoment(first, 3, 24, 10, 15)), OperationID: ledger.General,
		Notes: i18n.T(lang, "testdata.fifo_general_receipt")}
	receiptIn.Lines = []ledger.BatchLineInput{stockLine(6, 90, 0), {AccountID: bank, Amount: ledger.Amount(-90 * denom)}}
	receipt, err := save("FIFO general receipt", receiptIn)
	if err != nil {
		return err
	}
	lot, vs, err := svc.CreateItemLot(ctx, receipt.ID, item)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test FIFO general lot", vs, err)
	}
	receiptIn.ID = receipt.ID
	receiptIn.Lines[0].LotID = lot.ID
	if _, err = save("FIFO general receipt lot", receiptIn); err != nil {
		return err
	}
	if err = post("FIFO general receipt", receipt.ID); err != nil {
		return err
	}
	// Списание из партии второй закупки (вторая партия кофе в очереди FIFO).
	lots, err := svc.ListItemLots(ctx, ledger.ItemLotFilter{Items: []ledger.ItemID{item}})
	if err != nil {
		return err
	}
	if len(lots) < 2 {
		return fmt.Errorf("seed test FIFO general expense: %d coffee lots, want at least 2", len(lots))
	}
	expenseIn := ledger.BatchInput{DateTime: FormatDateTime(tdMoment(first, 3, 25, 11, 40)), OperationID: ledger.General,
		Notes: i18n.T(lang, "testdata.fifo_general_expense"),
		Lines: []ledger.BatchLineInput{stockLine(-1, -12, lots[1].ID), {AccountID: expense, Amount: ledger.Amount(12 * denom)}}}
	b, err := save("FIFO general expense", expenseIn)
	if err != nil {
		return err
	}
	return post("FIFO general expense", b.ID)
}

// seedTestFIFORefs создает группу FIFO и ее номенклатуру; возвращает справочники с ней, услугой доставки и местами
// хранения.
func seedTestFIFORefs(ctx context.Context, svc *Service, accounts map[string]tdAccount, params CreateParams) (tdPurchRefs, error) {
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
	group, vs, err := svc.CreateItemGroup(ctx, ledger.ItemGroupInput{Code: tdGroupFIFO,
		Name: i18n.T(params.Language, "testdata.fifo_group"), ExpenseAccount: expense, IncomeAccount: income, CostAccount: expense,
		CostMethod: ledger.CostFIFO})
	if err != nil || len(vs) > 0 {
		return refs, seedFailure("seed test FIFO group", vs, err)
	}
	units, err := svc.ListUnits(ctx)
	if err != nil {
		return refs, err
	}
	unitByCode := map[string]ledger.Unit{}
	for _, u := range units {
		unitByCode[u.Code] = u
	}
	for _, it := range []struct{ key, unit string }{{tdCoffeeKey, "kg"}, {tdTeaKey, "pcs"}} {
		created, ivs, cerr := svc.CreateItem(ctx, ledger.ItemInput{Group: group.ID, Name: i18n.T(params.Language, it.key),
			Type: ledger.ItemTypeItem, Unit: unitByCode[it.unit].ID})
		if cerr != nil || len(ivs) > 0 {
			return refs, seedFailure("seed test FIFO item "+it.key, ivs, cerr)
		}
		refs.items[it.key], refs.itemDenom[it.key] = created.ID, unitByCode[it.unit].Denom
	}
	return refs, loadTestPurchRefs(ctx, svc, refs, params, tdServiceKey)
}

// seedTestVendor создает тестовый договор вида «С поставщиком» с партнером partner: счет баланса - «Расчеты с
// поставщиками», издержек - транспорт, склад MAIN, шаблон - 4 кг кофе на 52, правило напоминаний «поставка 23-го
// числа». Договор открыт; проведены поставка кофе (партия FIFO) и услуги доставки на 60 с оплатой 30 с расчетного счета
// и платеж поставщику 40 (переплата 10), затем возврат переплаты 10 на расчетный счет (расчеты закрыты); черновик
// поставки по шаблону не проведен.
func seedTestVendor(ctx context.Context, svc *Service, refs tdPurchRefs, accounts map[string]tdAccount,
	partner ledger.AnalyticSetID, first time.Time, params CreateParams) error {
	ids := make([]ledger.AccountID, 3)
	for i, path := range [][]string{tdPayables, tdTransport, tdChecking} {
		var err error
		if ids[i], err = testAccountID(accounts, params, path); err != nil {
			return err
		}
	}
	denom := int64(params.Currency.Denom)
	line := func(key string, qty, units int64) ledger.ContractVendorLineInput {
		return ledger.ContractVendorLineInput{ItemID: refs.items[key], Qty: ledger.Quantity(qty * int64(refs.itemDenom[key])),
			Amount: ledger.Amount(units * denom)}
	}
	template := []ledger.ContractVendorLineInput{line(tdCoffeeKey, 4, 52)}
	main := refs.locations[ledger.DefaultLocationCode]
	c, vs, err := svc.CreateContract(ctx, ledger.ContractInput{AnalyticSetID: partner, Kind: ledger.ContractKindVendor,
		Currency: params.Currency.ID, DateStart: tdDate(first, 3, 1), DateEnd: tdYMD(first.AddDate(1, 0, 0)),
		Note: i18n.T(params.Language, "testdata.contract_vendor"), Vendor: &ledger.ContractVendorInput{BalanceAccountID: ids[0],
			ExpenseAccountID: ids[1], LocationID: main, Template: template}}, false)
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test vendor contract", vs, err)
	}
	if _, vs, err = svc.ReplaceContractRemindRules(ctx, c.ID, []ledger.ContractRemindRuleInput{
		{Operation: ledger.ContractOpDelivery, Period: ledger.RemindMonth, DayNo: 23}}); err != nil || len(vs) > 0 {
		return seedFailure("seed test remind rules of the vendor contract", vs, err)
	}
	post := func(what string, b ledger.ContractBatch, vs []ledger.Violation, err error) error {
		if err != nil || len(vs) > 0 {
			return seedFailure("create "+what, vs, err)
		}
		if _, vs, err = svc.PostContractBatch(ctx, b.ID); err != nil || len(vs) > 0 {
			return seedFailure("post "+what, vs, err)
		}
		return nil
	}
	opening, vs, err := svc.CreateStateOperation(ctx, ledger.ContractStateOperationInput{ContractID: c.ID,
		Operation: ledger.ContractOpOpen, DateTime: FormatDateTime(tdMoment(first, 3, 2, 9, 40)),
		Note: i18n.T(params.Language, "testdata.vendor_open_note")})
	if err = post("opening of the test vendor contract", opening, vs, err); err != nil {
		return err
	}
	delivery, vs, err := svc.CreateVendorDelivery(ctx, ledger.ContractVendorDeliveryInput{ContractID: c.ID,
		DateTime: FormatDateTime(tdMoment(first, 3, 23, 10, 7)), Note: i18n.T(params.Language, "testdata.vendor_delivery"),
		LocationID: main, AccountID: ids[2], Amount: ledger.Amount(30 * denom),
		Lines: []ledger.ContractVendorLineInput{line(tdCoffeeKey, 4, 52), line(tdServiceKey, 1, 8)}})
	if err = post("delivery of the test vendor contract", delivery, vs, err); err != nil {
		return err
	}
	payment, vs, err := svc.CreateVendorPayment(ctx, ledger.ContractVendorPaymentInput{ContractID: c.ID,
		Operation: ledger.ContractOpPayment, DateTime: FormatDateTime(tdMoment(first, 3, 26, 13, 13)),
		Note: i18n.T(params.Language, "testdata.vendor_payment"), AccountID: ids[2], Amount: ledger.Amount(40 * denom)})
	if err = post("payment of the test vendor contract", payment, vs, err); err != nil {
		return err
	}
	refund, vs, err := svc.CreateVendorPayment(ctx, ledger.ContractVendorPaymentInput{ContractID: c.ID,
		Operation: ledger.ContractOpRefund, DateTime: FormatDateTime(tdMoment(first, 3, 27, 14, 21)),
		Note: i18n.T(params.Language, "testdata.vendor_refund"), AccountID: ids[2], Amount: ledger.Amount(10 * denom)})
	if err = post("refund of the test vendor contract", refund, vs, err); err != nil {
		return err
	}
	_, vs, err = svc.CreateVendorDelivery(ctx, ledger.ContractVendorDeliveryInput{ContractID: c.ID,
		DateTime: FormatDateTime(tdMoment(first, 3, 28, 11, 11)), Note: i18n.T(params.Language, "testdata.vendor_delivery_planned"),
		LocationID: main, Lines: template})
	if err != nil || len(vs) > 0 {
		return seedFailure("seed test planned vendor delivery", vs, err)
	}
	return nil
}
