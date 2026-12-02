//go:build loadtest

package loadtest

import (
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// Дни месяца сценария для движения по счету, обмена валюты.
const (
	movementDay1, movementDay2 = 8, 18
	exchangeDay                = 12
)

// euro - вторая валюта сценария для обмена: код и точность (центы).
var euro = ledger.Currency{ID: "EUR", Symbol: "€", Name: "Euro", Denom: denom}

// setupEuro создает валюту EUR (вместе с торговым счетом) и счет "Euro cash" в ней под корневым счетом активов,
// а также счет итога закрытия периодов под корневым счетом капитала.
func (w *world) setupEuro() {
	all, err := w.svc.ListAccounts(w.ctx)
	check(w.t, "list accounts", nil, err)
	roots := map[ledger.KindID]ledger.AccountID{}
	for _, a := range all {
		if a.ParentID == 0 && !a.IsTrading && roots[a.Kind] == 0 {
			roots[a.Kind] = a.ID
		}
	}
	_, vs, err := w.svc.CreateCurrency(w.ctx, euro)
	check(w.t, "create currency EUR", vs, err)
	a, vs, err := w.svc.CreateAccount(w.ctx, ledger.AccountInput{Parent: roots[ledger.KindAssets], Code: "euro",
		Name: "Euro cash", Currency: euro.ID, MoneyAccount: ledger.FlagYes})
	check(w.t, "create account euro", vs, err)
	w.acc.euro = a.ID
	a, vs, err = w.svc.CreateAccount(w.ctx, ledger.AccountInput{Parent: roots[ledger.KindEquity], Code: "retained",
		Name: "Retained earnings", Currency: w.cur.ID})
	check(w.t, "create account retained", vs, err)
	w.acc.retained = a.ID
}

// accountMovement создает и разносит документ «Движение по счету» по кассе: несколько расходов на разные счета и приход.
func (w *world) accountMovement(day int) {
	line := func(acc ledger.AccountID, lo, hi int, sign int64) ledger.AccountMovementLineInput {
		return ledger.AccountMovementLineInput{AccountID: acc,
			Amount: ledger.Amount(sign * int64(lo+w.rnd.Intn(hi-lo)) * denom), Note: "Cash movement"}
	}
	in := ledger.AccountMovementInput{DateTime: dt(w.at(day, 16, w.rnd.Intn(30))), Note: "Wallet movement", AccountID: w.acc.wallet,
		Lines: []ledger.AccountMovementLineInput{line(w.acc.utilities, 10, 40, -1), line(w.acc.mobile, 5, 20, -1),
			line(w.acc.taxes, 5, 30, -1), line(w.acc.householdExp, 10, 60, -1), line(w.acc.sales, 20, 80, 1)}}
	saved, ok := call(w.rec, "movement_create", func() (ledger.AccountMovementTable, []ledger.Violation, error) {
		return w.svc.CreateAccountMovement(w.ctx, in)
	})
	if !ok {
		return
	}
	w.rec.doc()
	call(w.rec, "movement_post", func() (ledger.AccountMovementTable, []ledger.Violation, error) {
		return w.svc.PostAccountMovement(w.ctx, saved.ID)
	})
}

// exchange заводит курс USD/EUR (меняется от месяца к месяцу) и создает и разносит обмен: USD с расчетного счета на евро.
func (w *world) exchange(m, day int) {
	// Евро за 100 долларов: тренд плюс случайный разброс.
	rate := int64(9200 + 5*m + w.rnd.Intn(200))
	moment := dt(w.at(day, 12, 0))
	call(w.rec, "rate_create", func() (ledger.ExchangeRate, []ledger.Violation, error) {
		return w.svc.CreateExchangeRate(w.ctx, ledger.ExchangeRateInput{DateTime: moment, From: w.cur.ID, To: euro.ID,
			FromAmount: 10000, ToAmount: ledger.Amount(rate)})
	})
	usd := int64(100+w.rnd.Intn(300)) * denom
	in := ledger.ExchangeInput{DateTime: moment, Note: "Currency exchange", FromAccountID: w.acc.checking, FromAmount: ledger.Amount(usd),
		ToAccountID: w.acc.euro, ToAmount: ledger.Amount(usd * rate / 10000)}
	saved, ok := call(w.rec, "exchange_create", func() (ledger.Exchange, []ledger.Violation, error) {
		return w.svc.CreateExchange(w.ctx, in)
	})
	if !ok {
		return
	}
	w.rec.doc()
	call(w.rec, "exchange_post", func() (ledger.Exchange, []ledger.Violation, error) {
		return w.svc.PostExchange(w.ctx, saved.ID)
	})
}

// closePeriod закрывает месяц по его последний день: расчет закрытия и само закрытие. Выполняется после отчетов месяца,
// так как после закрытия проводки доходов и расходов месяца обнулены итоговой операцией.
func (w *world) closePeriod() {
	last := w.monthStart.AddDate(0, 1, -1)
	in := ledger.PeriodCloseInput{CloseDate: ymd(last), IncomeAccount: w.acc.retained, ExpenseAccount: w.acc.retained,
		Note: "Month close"}
	if _, ok := query(w.rec, "period_close_preview", func() (ledger.PeriodClosePreview, error) {
		p, err := w.svc.PreviewPeriodClose(w.ctx, in)
		return p, violationsError(p.Violations, err)
	}); !ok {
		return
	}
	call(w.rec, "period_close", func() (ledger.PeriodClose, []ledger.Violation, error) {
		return w.svc.ClosePeriod(w.ctx, in)
	})
}
