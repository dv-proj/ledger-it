package database

import (
	"database/sql"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ensureEUR создает торговый счет EUR (нужен проводкам при разных валютах).
func (e *inventEnv) ensureEUR() {
	e.t.Helper()
	e.inTx(func(tx *sql.Tx) {
		if err := ensureTradingAccounts(e.ctx, tx, []ledger.CurrencyID{"EUR"}); err != nil {
			e.t.Fatal(err)
		}
	})
}

// setOverride задает счет остатка "N/O" шапки по операции журнала: у списания from_account_id, иначе to_account_id.
func setOverride(in *ledger.InventInput, acc ledger.AccountID) {
	if in.OperationID == ledger.InventWriteoffOperation {
		in.FromAccountID = acc
	} else {
		in.ToAccountID = acc
	}
}

// Поступление с N/O: счет шапки заменяет счета строк в проводках и ключах остатков; счета самих строк в БД не
// меняются; валюта строк - валюта N/O счета (суммы складываются, смешанные валюты собственных счетов строк не мешают).
func TestIncomeOverride(t *testing.T) {
	env := newInventEnv(t)
	in := env.in(env.ln(2, 1000, env.eur), env.ln(3, 500, env.usd))
	setOverride(&in, env.usd2) // собственные счета строк: EUR и USD (ASSET - равен парному, но N/O его заменяет)
	j := env.newJ(in)
	if j.ToAccount.ID != env.usd2 || j.ToAccount.Currency.ID != "USD" || j.FromAccount.ID != env.usd || j.FromLocation.ID != 0 ||
		j.ToLocation.ID != ledger.LocationID(env.loc) || j.AmountSum != 1500 {
		t.Fatalf("saved journal: from %+v, to %+v, locations %+v / %+v, sum %d", j.FromAccount, j.ToAccount, j.FromLocation,
			j.ToLocation, j.AmountSum)
	}
	if j.Lines[0].Account.ID != env.eur || j.Lines[1].Account.ID != env.usd {
		t.Errorf("own line accounts = %d, %d", j.Lines[0].Account.ID, j.Lines[1].Account.ID)
	}
	posted := env.postJ(j.ID)
	if want := []string{"ASSET: -1500", "ASSET2: 1000", "ASSET2: 500"}; !reflect.DeepEqual(lineCodes(env.batchOf(posted.BatchID)), want) {
		t.Errorf("lines = %v, want %v", lineCodes(env.batchOf(posted.BatchID)), want)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ? AND ledger_account_id = ?`, int64(env.item), int64(env.usd2)); got != 1 {
		t.Errorf("stock rows on the override account = %d, want 1", got)
	}
	if got := env.queryInt(`SELECT count(*) FROM item_stocks WHERE item_id = ? AND ledger_account_id <> ?`, int64(env.item), int64(env.usd2)); got != 0 {
		t.Errorf("stock rows on other accounts = %d, want 0", got)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock = %s, want 5/1500", got)
	}
	// Счета строк журнала остались прежними и после разноски.
	if got := env.queryStr(`SELECT group_concat(ledger_account_id || ':' || currency_id, ',') FROM (SELECT * FROM invent_trans
	  WHERE invent_journal_id = ? ORDER BY id)`, int64(j.ID)); got != itoa(int64(env.eur))+":EUR,"+itoa(int64(env.usd))+":USD" {
		t.Errorf("stored line accounts = %s", got)
	}
	un := env.unpostJ(j.ID)
	if un.ToAccount.ID != env.usd2 || un.Lines[0].Account.ID != env.eur {
		t.Errorf("after unposting: %+v", un)
	}
}

// Поступление с N/O в другой валюте, чем парный счет: торговые проводки по валюте N/O, а не строк; amount_sum
// обязателен; валюта строки - валюта N/O.
func TestIncomeOverrideCurrency(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	rates := env.rates()
	in := env.in(env.ln(2, 1000, env.usd2)) // парный счет ASSET (USD), N/O EUROS (EUR); сумма строки - в EUR
	setOverride(&in, env.eur)
	if j := env.newJ(in); j.AmountSum != 0 {
		t.Errorf("amount_sum of different currencies must be kept as entered, got %d", j.AmountSum)
	} else if vs := env.postViolations(j.ID); !reflect.DeepEqual(vs, [][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}) {
		t.Errorf("violations = %v", vs)
	}
	in.AmountSum = 1100 // 1100 USD за 1000 EUR
	j := env.postJ(env.newJ(in).ID)
	want := []string{"ASSET: -1100", "EUROS: 1000", cTradingOf("USD") + ": 1100", cTradingOf("EUR") + ": -1000"}
	if got := lineCodes(env.batchOf(j.BatchID)); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "EUR"); got != "2/1000" {
		t.Errorf("stock = %s, want 2/1000", got)
	}
	if got := env.ratesSince(rates); len(got) != 1 {
		t.Errorf("rates = %v", got)
	}
}

// postViolations пытается разнести журнал и возвращает пары "поле, ключ" нарушений (nil - журнал разнесен).
func (e *inventEnv) postViolations(id ledger.InventJournalID) [][2]string {
	e.t.Helper()
	_, vs, err := e.svc.PostInventJournal(e.ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	if len(vs) == 0 {
		return nil
	}
	return pairsOf(vs)
}

// Списание с N/O: остаток списывается со счета шапки, а не со счета строки; счета строк в БД не меняются.
func TestWriteoffOverride(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	env.receive(5, 1500, env.usd2)
	b0 := env.snapshot()
	in := env.wo(env.ln(2, 600, env.eur)) // собственный счет строки - EUR, N/O - ASSET2
	in.CounterpartyID = cp
	setOverride(&in, env.usd2)
	j := env.newJ(in)
	if j.FromAccount.ID != env.usd2 || j.ToAccount.ID != env.usd || j.FromLocation.ID != ledger.LocationID(env.loc) ||
		j.ToLocation.ID != 0 || j.AmountSum != 600 || j.Lines[0].Account.ID != env.eur {
		t.Fatalf("saved journal = %+v", j)
	}
	p := env.postJ(j.ID)
	b := env.batchOf(p.BatchID)
	if want := []string{"ASSET: 600", "ASSET2: -600"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[0].Counterparty.ID != cp || b.Lines[1].Qty != -2 || b.Lines[1].Location.ID != ledger.LocationID(env.loc) {
		t.Errorf("batch lines = %+v", b.Lines)
	}
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "3/900" {
		t.Errorf("stock = %s, want 3/900", got)
	}
	if got := env.moved(b0, "ASSET2"); got != -600 {
		t.Errorf("balance change of ASSET2 = %d", got)
	}
	if got := env.queryInt(`SELECT ledger_account_id FROM invent_trans WHERE invent_journal_id = ?`, int64(j.ID)); got != int64(env.eur) {
		t.Errorf("stored line account = %d, want %d", got, env.eur)
	}
	env.unpostJ(j.ID)
	if got := env.stockRow(env.item, ledger.LocationID(env.loc), "USD"); got != "5/1500" {
		t.Errorf("stock after unposting = %s, want 5/1500", got)
	}
}

// Нарушения с N/O: общая валюта переопределяет смешанные счета строк; пустой счет строки допустим при N/O;
// парный счет равен N/O - нарушение по полю N/O; нет торгового счета валюты N/O - по полю N/O.
func TestOverrideViolations(t *testing.T) {
	env := newInventEnv(t)
	env.receive(5, 1500, env.usd2)
	acc3 := env.createOK(ledger.AccountInput{Code: "ASSET3", Name: "ASSET3", Currency: "USD", Kind: ledger.KindAssets}).ID
	for i, op := range []ledger.InventOperationID{ledger.InventIncomeOperation, ledger.InventWriteoffOperation} {
		// Товар без счета по умолчанию; для списания лежит на двух счетах, поэтому счет строки не подставляется.
		noAcc := env.goods(env.createGroup("NOACC"+itoa(int64(i))).ID, "NoAccount"+itoa(int64(i)))
		if op == ledger.InventWriteoffOperation {
			for _, acc := range []ledger.AccountID{env.usd2, acc3} {
				env.postJ(env.newJ(env.in(ledger.InventLineInput{ItemID: noAcc.ID, Qty: 5, Amount: 100, AccountID: acc})).ID)
			}
		}
		base := func(lines ...ledger.InventLineInput) ledger.InventInput {
			in := env.in(lines...)
			if op == ledger.InventWriteoffOperation {
				in = env.wo(lines...)
			}
			return in
		}
		pair, over := op.PairAccountField(), op.OverrideAccountField()
		noLine := ledger.InventLineInput{ItemID: noAcc.ID, Qty: 1, Amount: 100}
		for name, tc := range map[string]struct {
			in   ledger.InventInput
			mod  func(in *ledger.InventInput)
			want [][2]string
		}{
			"mixed without override": {base(env.ln(1, 100, env.usd2), env.ln(1, 100, env.eur)), func(*ledger.InventInput) {},
				[][2]string{{"lines", ledger.KeyInventLinesCurrencyMixed}}},
			"mixed with override": {base(env.ln(1, 100, env.usd2), env.ln(1, 100, env.eur)),
				func(in *ledger.InventInput) { setOverride(in, env.usd2) }, nil},
			"no line account without override": {base(noLine), func(*ledger.InventInput) {},
				[][2]string{{"lines[0].account_id", ledger.KeyInventLineAccountRequired}}},
			"no line account with override": {base(noLine), func(in *ledger.InventInput) { setOverride(in, env.usd2) }, nil},
			"override equals pair": {base(env.ln(1, 100, env.usd2)), func(in *ledger.InventInput) { setOverride(in, env.usd) },
				[][2]string{{over, ledger.KeyInventAccountsSame}}},
			"line equals pair, override differs": {base(env.ln(1, 100, env.usd)), func(in *ledger.InventInput) { setOverride(in, env.usd2) }, nil},
			"no pair": {base(env.ln(1, 100, env.usd2)), func(in *ledger.InventInput) { setPair(in, 0); setOverride(in, env.usd2) },
				[][2]string{{pair, ledger.KeyInventPairAccountRequired}}},
		} {
			tc.mod(&tc.in)
			j := env.newJ(tc.in)
			if got := env.postViolations(j.ID); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("%s %s: violations = %v, want %v", op, name, got, tc.want)
			}
		}
	}
}

// Нет торгового счета валюты N/O: нарушение указывает на поле N/O счета.
func TestOverrideTradingMissing(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	env.receive(5, 1500, env.usd2)
	for _, op := range []ledger.InventOperationID{ledger.InventIncomeOperation, ledger.InventWriteoffOperation} {
		in := env.in(env.ln(1, 100, env.usd2))
		if op == ledger.InventWriteoffOperation {
			in = env.wo(env.ln(1, 100, env.usd2))
		}
		setOverride(&in, env.eur)
		in.AmountSum = 90
		j := env.newJ(in)
		id := env.queryInt(`SELECT id FROM ledger_accounts WHERE account_kind_id = 'trading' AND is_virtual = 0 AND currency_id = 'EUR'`)
		if id == 0 {
			t.Fatal("no EUR trading account")
		}
		// Торговый счет EUR удаляется на время проверки и создается заново.
		if dvs, err := env.svc.DeleteAccount(env.ctx, ledger.AccountID(id)); err != nil || len(dvs) > 0 {
			t.Fatalf("delete trading account: %v, %v", dvs, err)
		}
		_, vs, err := env.svc.PostInventJournal(env.ctx, j.ID)
		if err != nil || len(vs) != 1 || vs[0].Field != op.OverrideAccountField() || vs[0].Key != ledger.KeyInventTradingAccountMissing ||
			vs[0].Params["currency_id"] != "EUR" {
			t.Errorf("%s: violations = %+v", op, vs)
		}
		env.ensureEUR()
	}
}

// Неиспользуемые поля шапки должны быть пустыми: место хранения-источник у поступления и получатель у списания;
// место хранения обязательно в поле своей операции; неизвестные места - по полю.
func TestInventUnusedFields(t *testing.T) {
	env := newInventEnv(t)
	loc := ledger.LocationID(env.loc)
	before := env.invDump()
	for name, tc := range map[string]struct {
		in   ledger.InventInput
		want [][2]string
	}{
		"income from location": {func() ledger.InventInput { in := env.in(env.ln(1, 10, env.usd2)); in.FromLocationID = loc; return in }(),
			[][2]string{{"from_location_id", ledger.KeyInventFieldUnused}}},
		"writeoff to location": {func() ledger.InventInput { in := env.wo(env.ln(1, 10, env.usd2)); in.ToLocationID = loc; return in }(),
			[][2]string{{"to_location_id", ledger.KeyInventFieldUnused}}},
		"income only from location": {func() ledger.InventInput { in := env.wo(env.ln(1, 10, env.usd2)); in.OperationID = "income"; return in }(),
			[][2]string{{"to_location_id", ledger.KeyInventLocationRequired}, {"from_location_id", ledger.KeyInventFieldUnused}}},
		"writeoff only to location": {func() ledger.InventInput {
			in := env.in(env.ln(1, 10, env.usd2))
			in.OperationID = "writeoff"
			return in
		}(),
			[][2]string{{"from_location_id", ledger.KeyInventLocationRequired}, {"to_location_id", ledger.KeyInventFieldUnused}}},
		"income unknown to": {func() ledger.InventInput { in := env.in(env.ln(1, 10, env.usd2)); in.ToLocationID = 9999; return in }(),
			[][2]string{{"to_location_id", ledger.KeyInventLocationUnknown}}},
		"writeoff unknown from": {func() ledger.InventInput { in := env.wo(env.ln(1, 10, env.usd2)); in.FromLocationID = 9999; return in }(),
			[][2]string{{"from_location_id", ledger.KeyInventLocationUnknown}}},
		"override unknown": {func() ledger.InventInput { in := env.in(env.ln(1, 10, env.usd2)); in.ToAccountID = 9999; return in }(),
			[][2]string{{"to_account_id", ledger.KeyInventAccountUnknown}}},
		"writeoff override unknown": {func() ledger.InventInput { in := env.wo(env.ln(1, 10, env.usd2)); in.FromAccountID = 9999; return in }(),
			[][2]string{{"from_account_id", ledger.KeyInventAccountUnknown}}},
		"override virtual": {func() ledger.InventInput {
			in := env.in(env.ln(1, 10, env.usd2))
			in.ToAccountID = ledger.AccountID(env.virtualAccount())
			return in
		}(), [][2]string{{"to_account_id", ledger.KeyInventAccountInvalid}}},
	} {
		_, vs, err := env.svc.CreateInventJournal(env.ctx, tc.in)
		if err != nil || !reflect.DeepEqual(pairsOf(vs), tc.want) {
			t.Errorf("%s: violations = %v, err = %v, want %v", name, pairsOf(vs), err, tc.want)
		}
	}
	if env.invDump() != before {
		t.Error("journals with violations changed the database")
	}
}
