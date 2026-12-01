package database

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Счета тестового плана (ledger.TestChart), на которые ссылаются тестовые операции: пути слагов кодов
// сегментов ("accountcode.<slug>"); полный код на языке БД строит ledger.ChartFullCode.
const (
	slugAssets   = "assets"
	slugIncome   = "income"
	slugExpenses = "expenses"
	// slugLiabilities - раздел «Обязательства».
	slugLiabilities = "liabilities"
)

var (
	tdCash       = []string{slugAssets, "cash"}
	tdChecking   = []string{slugAssets, "bank", "checking"}
	tdSavings    = []string{slugAssets, "bank", "savings"}
	tdReceivable = []string{slugAssets, "receivables"}
	tdCreditCard = []string{slugLiabilities, "credit_card"}
	tdLoans      = []string{slugLiabilities, "loans"}
	tdOpening    = []string{"equity", "opening"}
	tdSalary     = []string{slugIncome, "salary"}
	tdInterest   = []string{slugIncome, "interest"}
	// Счет дохода по процентам вкладов.
	tdDepositInterest = []string{slugIncome, "deposit_interest"}
	tdFood            = []string{slugExpenses, "food"}
	tdRent            = []string{slugExpenses, "housing", "rent"}
	tdUtilities       = []string{slugExpenses, "housing", "utilities"}
	tdTransport       = []string{slugExpenses, "transport"}
	// Счета в иностранных валютах: первая и вторая валюты из ledger.TestForeignCurrencies.
	tdForeignA  = []string{slugAssets, "foreign", "foreign_first"}
	tdForeignB  = []string{slugAssets, "foreign", "foreign_second"}
	tdFreelance = []string{slugIncome, "freelance"}
	tdTravel    = []string{slugExpenses, "travel", "abroad"}
)

// Торговые счета валют: путь из маркера tradingMarker и номера валюты - "0" (валюта БД по умолчанию), "1" и
// "2" (первая и вторая иностранные валюты, ledger.TestForeignCurrencies). Полный код строит tradingCode.
const tradingMarker = "@trading"

var (
	tdTradingDefault = []string{tradingMarker, "0"}
	tdTradingA       = []string{tradingMarker, "1"}
	tdTradingB       = []string{tradingMarker, "2"}
)

// Полные коды значений аналитики COUNTERPARTY тестовых данных (ledger.TestCounterpartyValues), наборы из которых
// используются в проводках и документах.
var (
	tdLandlord = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyPartners, ledger.TestCounterpartyLandlord)
	tdFriend   = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyPartners, ledger.TestCounterpartyFriend)
	tdBank     = ledger.TestCounterpartyFullCode(ledger.TestCounterpartyBank)
)

// Ключи примечаний, используемые в нескольких операциях.
const (
	noteGroceriesCard = "testdata.groceries_card"
	noteSalary        = "testdata.salary"
	noteRent          = "testdata.rent"
)

// tdLine - проводка тестовой операции: счет (путь слагов, nil - строка без счета), сумма в целых единицах
// валюты счета (дебет положителен, кредит отрицателен) и значение аналитики COUNTERPARTY (полный код, проводка
// получает набор из него; пусто - без набора).
type tdLine struct {
	account []string
	units   int64
	value   string
}

// tdBatch - тестовая операция: месяц (1 - три месяца назад, 3 - прошлый), день, время, ключ примечания,
// проводки и признак проведения. Все операции - общие (ledger.General); обмен валюты записан проводками по
// обычным счетам двух валют и проводками по торговым счетам этих валют, обнуляющими сумму каждой валюты.
type tdBatch struct {
	month, day, hour, minute int
	noteKey                  string
	lines                    []tdLine
	posted                   bool
}

// testBatches возвращает тестовые операции в хронологическом порядке: проведенные (начальные остатки,
// зарплата, заем и частичный возврат, долг и частичный возврат, траты, покупка и продажа иностранной
// валюты (обмен валюты), траты и поступление в иностранной валюте, обмен иностранной валюты на валюту по
// умолчанию и трата последней), затем непроведенные (в том числе операции с
// иностранными валютами и намеренно некорректный черновик с тремя валютами).
// Все дни не позже 28-го, поэтому даты всегда раньше первого числа текущего месяца. Моменты операций
// с обменом валют различны: курс, выведенный при проведении, не перезаписывает курсы других операций.
func testBatches() []tdBatch {
	return []tdBatch{
		{1, 1, 9, 0, "testdata.initial_balances", []tdLine{{tdCash, 800, ""}, {tdChecking, 3000, ""}, {tdSavings, 10000, ""},
			{tdCreditCard, -400, ""}, {tdOpening, -13400, ""}}, true},
		{1, 5, 10, 30, noteSalary, []tdLine{{tdChecking, 2500, ""}, {tdSalary, -2500, tdEmployer}}, true},
		{1, 6, 18, 5, noteRent, []tdLine{{tdRent, 900, tdLandlord}, {tdChecking, -900, ""}}, true},
		{1, 8, 13, 15, "testdata.groceries_cash", []tdLine{{tdFood, 120, ""}, {tdCash, -120, ""}}, true},
		{1, 10, 11, 0, "testdata.loan_received", []tdLine{{tdChecking, 2000, ""}, {tdLoans, -2000, tdFriend}}, true},
		{1, 12, 16, 40, "testdata.money_lent", []tdLine{{tdReceivable, 300, ""}, {tdCash, -300, ""}}, true},
		{1, 15, 19, 20, "testdata.utilities", []tdLine{{tdUtilities, 110, ""}, {tdChecking, -110, ""}}, true},
		{1, 18, 11, 0, "testdata.fx_buy_first", []tdLine{{tdForeignA, 1000, ""}, {tdTradingA, -1000, ""}, {tdTradingDefault, 1100, ""},
			{tdChecking, -1100, ""}}, true},
		{1, 20, 8, 45, "testdata.transport_cash", []tdLine{{tdTransport, 45, ""}, {tdCash, -45, ""}}, true},
		{1, 22, 15, 20, "testdata.fx_buy_second", []tdLine{{tdForeignB, 1500, ""}, {tdTradingB, -1500, ""}, {tdTradingDefault, 1650, ""},
			{tdChecking, -1650, ""}}, true},
		{2, 1, 10, 0, noteSalary, []tdLine{{tdChecking, 2500, ""}, {tdSalary, -2500, tdEmployer}}, true},
		{2, 3, 18, 10, noteRent, []tdLine{{tdRent, 900, tdLandlord}, {tdChecking, -900, ""}}, true},
		{2, 4, 12, 30, "testdata.fx_buy_first_again", []tdLine{{tdForeignA, 500, ""}, {tdTradingA, -500, ""}, {tdTradingDefault, 575, ""},
			{tdChecking, -575, ""}}, true},
		{2, 7, 12, 0, "testdata.loan_repayment", []tdLine{{tdLoans, 500, tdFriend}, {tdChecking, -500, ""}}, true},
		{2, 9, 17, 50, noteGroceriesCard, []tdLine{{tdFood, 150, ""}, {tdCreditCard, -150, ""}}, true},
		{2, 10, 9, 40, "testdata.fx_hotel", []tdLine{{tdTravel, 300, ""}, {tdForeignA, -300, ""}}, true},
		{2, 12, 20, 10, "testdata.fx_restaurant", []tdLine{{tdTravel, 85, ""}, {tdForeignA, -85, ""}}, true},
		{2, 14, 14, 25, "testdata.money_returned", []tdLine{{tdCash, 100, ""}, {tdReceivable, -100, ""}}, true},
		{2, 16, 10, 15, "testdata.fx_sell_second", []tdLine{{tdChecking, 500, ""}, {tdTradingDefault, -500, ""}, {tdTradingB, 450, ""},
			{tdForeignB, -450, ""}}, true},
		{2, 18, 9, 0, "testdata.interest", []tdLine{{tdSavings, 25, ""}, {tdInterest, -25, ""}}, true},
		{2, 21, 8, 30, "testdata.transport_cash", []tdLine{{tdTransport, 60, ""}, {tdCash, -60, ""}}, true},
		{2, 22, 20, 0, "testdata.utilities", []tdLine{{tdUtilities, 95, ""}, {tdChecking, -95, ""}}, true},
		{2, 25, 13, 0, "testdata.fx_payment_received", []tdLine{{tdForeignB, 800, ""}, {tdFreelance, -800, ""}}, true},
		{3, 1, 10, 0, noteSalary, []tdLine{{tdChecking, 2600, ""}, {tdSalary, -2600, tdEmployer}}, true},
		{3, 3, 18, 0, noteRent, []tdLine{{tdRent, 900, tdLandlord}, {tdChecking, -900, ""}}, true},
		{3, 5, 16, 45, "testdata.fx_exchange_for_groceries", []tdLine{{tdCash, 60, ""}, {tdTradingDefault, -60, ""}, {tdTradingA, 55, ""},
			{tdForeignA, -55, ""}}, true},
		{3, 5, 16, 50, "testdata.fx_groceries_abroad", []tdLine{{tdFood, 60, ""}, {tdCash, -60, ""}}, true},
		{3, 10, 12, 0, "testdata.loan_repayment", []tdLine{{tdLoans, 500, tdFriend}, {tdChecking, -500, ""}}, true},
		{3, 12, 13, 35, "testdata.groceries_cash", []tdLine{{tdFood, 200, ""}, {tdCash, -200, ""}}, true},
		{3, 16, 8, 15, "testdata.transport_card", []tdLine{{tdTransport, 70, ""}, {tdCreditCard, -70, ""}}, true},
		{3, 25, 9, 0, "testdata.interest", []tdLine{{tdSavings, 25, ""}, {tdInterest, -25, ""}}, true},
		{3, 26, 21, 10, "testdata.draft_unbalanced", []tdLine{{tdFood, 30, ""}, {tdCash, -25, ""}}, false},
		{3, 27, 19, 0, "testdata.utilities_planned", []tdLine{{tdUtilities, 120, ""}, {tdChecking, -120, ""}}, false},
		{3, 27, 22, 30, "testdata.draft_incomplete", []tdLine{{tdFood, 40, ""}, {nil, -40, ""}}, false},
		{3, 28, 10, 0, "testdata.transfer", []tdLine{{tdSavings, 500, ""}, {tdChecking, -500, ""}}, false},
		{3, 28, 12, 0, "testdata.fx_planned_purchase", []tdLine{{tdForeignA, 400, ""}, {tdTradingA, -400, ""}, {tdTradingDefault, 460, ""},
			{tdChecking, -460, ""}}, false},
		{3, 28, 14, 0, "testdata.draft_three_currencies", []tdLine{{tdForeignA, 100, ""}, {tdForeignB, 50, ""},
			{tdChecking, -150, ""}}, false},
		{3, 28, 16, 0, "testdata.fx_draft_incomplete", []tdLine{{tdForeignB, 200, ""}, {tdChecking, 0, ""}}, false},
	}
}

// seedTestOperations добавляет в только что созданную БД тестовые операции: каждая сохраняется через
// SaveBatch, проведенные - проводятся через PostBatch (остатки и проверки - как в рабочем коде).
// Даты строятся от текущего момента (now): три предыдущих календарных месяца (UTC), все - раньше
// первого числа текущего месяца. Любое нарушение или ошибка прерывает создание.
func seedTestOperations(ctx context.Context, db *sql.DB, params CreateParams) error {
	svc := &Service{db: db}
	ids, err := testAccountsByFullCode(ctx, db)
	if err != nil {
		return err
	}
	analyticSets, err := testAnalyticSetsByFullCode(ctx, db)
	if err != nil {
		return err
	}
	cur := now().UTC()
	first := time.Date(cur.Year(), cur.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, b := range testBatches() {
		in, ierr := b.input(ids, analyticSets, first, params)
		if ierr != nil {
			return ierr
		}
		if ierr = saveAndPost(ctx, svc, in, b); ierr != nil {
			return ierr
		}
	}
	if err = seedTestExchanges(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	if err = seedTestLocationAccounts(ctx, svc, ids, params); err != nil {
		return err
	}
	if err = seedTestInvent(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	if err = seedTestPurchSales(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	if err = seedTestFIFO(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	if err = seedTestContracts(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	if err = seedTestAccountMovements(ctx, svc, ids, analyticSets, first, params); err != nil {
		return err
	}
	return seedTestPeriodClose(ctx, svc, first, params)
}

// seedTestPeriodClose закрывает период на последний день позапрошлого месяца (месяц 2 тестовых данных; черновики
// тестовых данных - не раньше 20-го числа прошлого месяца, поэтому закрытию не мешают). Счета капитала - сохраненные
// при создании плана счетов; нарушение или ошибка прерывает создание.
func seedTestPeriodClose(ctx context.Context, svc *Service, first time.Time, params CreateParams) error {
	date := tdYMD(tdMoment(first, 3, 1, 0, 0).AddDate(0, 0, -1))
	if _, vs, err := svc.ClosePeriod(ctx, ledger.PeriodCloseInput{CloseDate: date,
		Note: i18n.T(params.Language, "testdata.period_close")}); err != nil || len(vs) > 0 {
		return seedFailure("seed test period close", vs, err)
	}
	return nil
}

// tdMoment возвращает момент тестовой записи: месяц (1 - три месяца назад, 3 - прошлый), день и время;
// first - первое число текущего месяца.
func tdMoment(first time.Time, month, day, hour, minute int) time.Time {
	return first.AddDate(0, month-4, day-1).Add(time.Duration(hour*60+minute) * time.Minute)
}

// input строит значения операции для сохранения: дата - от первого числа текущего месяца first.
// Сумма проводки переводится в минимальные единицы валюты счета.
func (b tdBatch) input(accounts map[string]tdAccount, analyticSets map[string]ledger.AnalyticSetID, first time.Time,
	params CreateParams) (ledger.BatchInput, error) {
	lang := params.Language
	at := tdMoment(first, b.month, b.day, b.hour, b.minute)
	in := ledger.BatchInput{DateTime: FormatDateTime(at), Notes: i18n.T(lang, b.noteKey),
		OperationID: ledger.General}
	for _, l := range b.lines {
		var acc tdAccount
		if l.account != nil {
			code := accountFullCode(params, l.account)
			var ok bool
			if acc, ok = accounts[code]; !ok {
				return in, fmt.Errorf("seed test data: account %q not found", code)
			}
		}
		var cp ledger.AnalyticSetID
		if l.value != "" {
			var ok bool
			if cp, ok = analyticSets[l.value]; !ok {
				return in, fmt.Errorf("seed test data: analytic value %q not found", l.value)
			}
		}
		in.Lines = append(in.Lines, ledger.BatchLineInput{AccountID: acc.id,
			Amount: ledger.Amount(l.units * int64(acc.denom)), AnalyticSetID: cp})
	}
	return in, nil
}

// accountFullCode строит полный код счета тестовой операции: торговый счет валюты (путь с маркером
// tradingMarker) или счет плана счетов по пути слагов.
func accountFullCode(params CreateParams, path []string) string {
	if path[0] != tradingMarker {
		return ledger.ChartFullCode(params.Language, path...)
	}
	cur := params.Currency.ID
	if n, _ := strconv.Atoi(path[1]); n > 0 {
		cur = ledger.TestForeignCurrencies(params.Currency.ID)[n-1]
	}
	return i18n.T(params.Language, tradingGroupCodeKey) + ledger.FullCodeSeparator + string(cur)
}

// saveAndPost сохраняет операцию и, если она проведенная, проводит ее; нарушение - ошибка.
func saveAndPost(ctx context.Context, svc *Service, in ledger.BatchInput, b tdBatch) error {
	batch, vs, err := svc.SaveBatch(ctx, in)
	if err != nil {
		return fmt.Errorf("seed test batch %q: %w", b.noteKey, err)
	}
	if len(vs) > 0 {
		return fmt.Errorf("seed test batch %q: violation %s", b.noteKey, vs[0].Message)
	}
	if !b.posted {
		return nil
	}
	if _, vs, err = svc.PostBatch(ctx, batch.ID); err != nil {
		return fmt.Errorf("post test batch %q: %w", b.noteKey, err)
	}
	if len(vs) > 0 {
		return fmt.Errorf("post test batch %q: violation %s", b.noteKey, vs[0].Message)
	}
	return nil
}

// tdAccount - счет для тестовых операций: id и делитель его валюты.
type tdAccount struct {
	id    ledger.AccountID
	denom ledger.Denom
}

// testAccountsByFullCode читает id и делитель валюты всех счетов по полному коду.
func testAccountsByFullCode(ctx context.Context, db *sql.DB) (map[string]tdAccount, error) {
	rows, err := db.QueryContext(ctx, `SELECT a.id, a.full_code, c.denom FROM ledger_accounts a
		JOIN currency c ON c.id = a.currency_id`)
	if err != nil {
		return nil, fmt.Errorf("read accounts for test data: %w", err)
	}
	defer func() { _ = rows.Close() }()
	res := map[string]tdAccount{}
	for rows.Next() {
		var acc tdAccount
		var code string
		if err = rows.Scan(&acc.id, &code, &acc.denom); err != nil {
			return nil, fmt.Errorf("scan account for test data: %w", err)
		}
		res[code] = acc
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read accounts for test data: %w", err)
	}
	return res, nil
}

// testAnalyticSetsByFullCode читает id наборов аналитик из одного значения по полному коду значения.
func testAnalyticSetsByFullCode(ctx context.Context, db *sql.DB) (map[string]ledger.AnalyticSetID, error) {
	res := map[string]ledger.AnalyticSetID{}
	err := scanRows(ctx, db, `SELECT i.set_id, v.full_code FROM analytic_set_item i
	  JOIN analytic_value v ON v.id = i.value_id
	  WHERE (SELECT count(*) FROM analytic_set_item c WHERE c.set_id = i.set_id) = 1`, nil,
		func(scan func(...any) error) error {
			var id ledger.AnalyticSetID
			var code string
			if err := scan(&id, &code); err != nil {
				return err
			}
			res[code] = id
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("read analytic sets for test data: %w", err)
	}
	return res, nil
}
