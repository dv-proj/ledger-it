package database

import (
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// location создает место хранения и возвращает его id.
func (e *inventEnv) location(code string) ledger.LocationID {
	e.t.Helper()
	l, vs, err := e.svc.CreateLocation(e.ctx, ledger.LocationInput{Code: code, Name: code})
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("create location %s: %v, %v", code, vs, err)
	}
	return l.ID
}

// tr возвращает значения перемещения: источник - MAIN + USD ASSET2, получатель - to + USD ASSET, переданные строки.
func (e *inventEnv) tr(to ledger.LocationID, lines ...ledger.InventLineInput) ledger.InventInput {
	return ledger.InventInput{DateTime: inventDT, Note: "transfer", OperationID: ledger.InventTransferOperation,
		FromLocationID: ledger.LocationID(e.loc), FromAccountID: e.usd2, ToLocationID: to, ToAccountID: e.usd, Lines: lines}
}

// tl возвращает строку перемещения с товаром env.item (счета строки у перемещения нет).
func (e *inventEnv) tl(qty ledger.Quantity, amount ledger.Amount) ledger.InventLineInput {
	return ledger.InventLineInput{ItemID: e.item, Qty: qty, Amount: amount}
}

// stockOn возвращает остаток товара в месте на счете в виде "qty/amount" или "none".
func (e *inventEnv) stockOn(loc ledger.LocationID, acc ledger.AccountID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull((SELECT qty || '/' || amount FROM item_stocks
	  WHERE item_id = ? AND location_id = ? AND ledger_account_id = ?), 'none')`, int64(e.item), int64(loc), int64(acc))
}

// Структура перемещения проверяется при сохранении: обязательные поля, неиспользуемый контрагент, неизвестные и
// неподходящие счета, строки; счет строки игнорируется (в БД NULL).
func TestTransferSaveViolations(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	cp := env.newCounterparty("CUST")
	loc2 := env.location("WH2")
	virtual, trading := ledger.AccountID(env.virtualAccount()), ledger.AccountID(env.tradingAccount())
	mod := func(f func(in *ledger.InventInput)) ledger.InventInput {
		in := env.tr(loc2, env.tl(2, 600))
		f(&in)
		return in
	}
	tests := []struct {
		name string
		in   ledger.InventInput
		want [][2]string
	}{
		{"valid", env.tr(loc2, env.tl(2, 600)), nil},
		{"source equals destination", mod(func(in *ledger.InventInput) {
			in.ToLocationID, in.ToAccountID = in.FromLocationID, in.FromAccountID
		}), nil},
		{"zero amount", mod(func(in *ledger.InventInput) { in.Lines[0].Amount = 0 }), nil},
		{"no from location", mod(func(in *ledger.InventInput) { in.FromLocationID = 0 }),
			[][2]string{{"from_location_id", ledger.KeyInventLocationRequired}}},
		{"no to location", mod(func(in *ledger.InventInput) { in.ToLocationID = 0 }),
			[][2]string{{"to_location_id", ledger.KeyInventLocationRequired}}},
		{"no from account", mod(func(in *ledger.InventInput) { in.FromAccountID = 0 }),
			[][2]string{{"from_account_id", ledger.KeyInventPairAccountRequired}}},
		{"no to account", mod(func(in *ledger.InventInput) { in.ToAccountID = 0 }),
			[][2]string{{"to_account_id", ledger.KeyInventPairAccountRequired}}},
		{"nothing", ledger.InventInput{DateTime: inventDT, OperationID: ledger.InventTransferOperation},
			[][2]string{{"from_location_id", ledger.KeyInventLocationRequired}, {"to_location_id", ledger.KeyInventLocationRequired},
				{"from_account_id", ledger.KeyInventPairAccountRequired}, {"to_account_id", ledger.KeyInventPairAccountRequired}}},
		{"counterparty", mod(func(in *ledger.InventInput) { in.CounterpartyID = cp }),
			[][2]string{{"counterparty_id", ledger.KeyInventFieldUnused}}},
		{"unknown locations", mod(func(in *ledger.InventInput) { in.FromLocationID, in.ToLocationID = 9998, 9999 }),
			[][2]string{{"from_location_id", ledger.KeyInventLocationUnknown}, {"to_location_id", ledger.KeyInventLocationUnknown}}},
		{"unknown accounts", mod(func(in *ledger.InventInput) { in.FromAccountID, in.ToAccountID = 9998, 9999 }),
			[][2]string{{"to_account_id", ledger.KeyInventAccountUnknown}, {"from_account_id", ledger.KeyInventAccountUnknown}}},
		{"virtual source", mod(func(in *ledger.InventInput) { in.FromAccountID = virtual }),
			[][2]string{{"from_account_id", ledger.KeyInventAccountInvalid}}},
		{"trading destination", mod(func(in *ledger.InventInput) { in.ToAccountID = trading }),
			[][2]string{{"to_account_id", ledger.KeyInventAccountInvalid}}},
		{"unknown item", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = 9999 }),
			[][2]string{{"lines[0].item_id", ledger.KeyInventItemUnknown}}},
		{"service", mod(func(in *ledger.InventInput) { in.Lines[0].ItemID = env.service }),
			[][2]string{{"lines[0].item_id", ledger.KeyInventItemService}}},
		{"zero qty", mod(func(in *ledger.InventInput) { in.Lines[0].Qty = 0 }),
			[][2]string{{"lines[0].qty", ledger.KeyInventQtyInvalid}}},
		{"negative qty", mod(func(in *ledger.InventInput) { in.Lines[0].Qty = -1 }),
			[][2]string{{"lines[0].qty", ledger.KeyInventQtyInvalid}}},
		{"negative amount", mod(func(in *ledger.InventInput) { in.Lines[0].Amount = -1 }),
			[][2]string{{"lines[0].amount", ledger.KeyInventAmountInvalid}}},
		{"negative amount_sum", mod(func(in *ledger.InventInput) { in.AmountSum = -1 }),
			[][2]string{{"amount_sum", ledger.KeyInventAmountInvalid}}},
		{"currencies differ, no amount_sum", mod(func(in *ledger.InventInput) { in.ToAccountID = env.eur }),
			[][2]string{{"amount_sum", ledger.KeyInventAmountSumRequired}}},
		{"currencies differ, amount_sum", mod(func(in *ledger.InventInput) { in.ToAccountID, in.AmountSum = env.eur, 500 }), nil},
		{"currencies differ, zero amounts, zero amount_sum", mod(func(in *ledger.InventInput) {
			in.ToAccountID, in.Lines[0].Amount = env.eur, 0
		}), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j, vs, err := env.svc.CreateInventJournal(env.ctx, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got := pairsOf(vs); len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("violations = %v, want %v", got, tt.want)
			}
			if len(tt.want) == 0 && (j.ID == 0 || j.Operation.ID != ledger.InventTransferOperation) {
				t.Errorf("journal = %+v", j)
			}
		})
	}
}

// Сохраненное перемещение: поля шапки как введены, контрагента и счетов строк нет (счет строки игнорируется),
// amount_sum при одной валюте - сумма строк, при разных - введенное значение; изменение и удаление черновика.
func TestTransferSave(t *testing.T) {
	env := newInventEnv(t)
	loc2 := env.location("WH2")
	in := env.tr(loc2, env.tl(2, 600), env.tl(1, 250))
	in.Lines[0].AccountID = env.usd // игнорируется
	in.AmountSum = 99999            // при одной валюте игнорируется
	j := env.newJ(in)
	if j.AmountSum != 850 || j.Counterparty.ID != 0 || j.FromLocation.ID != ledger.LocationID(env.loc) || j.ToLocation.ID != loc2 ||
		j.FromAccount.ID != env.usd2 || j.ToAccount.ID != env.usd || j.FromAccount.Currency.ID != "USD" || j.ToAccount.Currency.ID != "USD" ||
		j.Operation.ID != ledger.InventTransferOperation || j.Operation.Label != "Transfer" || j.Posted || len(j.Lines) != 2 {
		t.Fatalf("journal = %+v", j)
	}
	for i, l := range j.Lines {
		if l.Account.ID != 0 || l.Item.ID != env.item || l.Qty != []ledger.Quantity{2, 1}[i] || l.Amount != []ledger.Amount{600, 250}[i] {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	if n := env.queryInt(`SELECT count(*) FROM invent_trans WHERE invent_journal_id = ? AND ledger_account_id IS NULL AND currency_id IS NULL`,
		int64(j.ID)); n != 2 {
		t.Errorf("lines without account = %d, want 2", n)
	}
	// Изменение: другая валюта получателя, сумма получателя вводится.
	env.ensureEUR()
	upd := env.tr(loc2, env.tl(2, 600))
	upd.ToAccountID, upd.AmountSum = env.eur, 700
	got, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, upd)
	if err != nil || len(vs) > 0 || got.AmountSum != 700 || got.ToAccount.Currency.ID != "EUR" || len(got.Lines) != 1 {
		t.Fatalf("update: %+v, %v, %v", got, vs, err)
	}
	if vs, err = env.svc.DeleteInventJournal(env.ctx, j.ID); err != nil || len(vs) > 0 {
		t.Errorf("delete: %v, %v", vs, err)
	}
	// Операция из списка типов и фильтр журналов.
	other := env.newJ(env.tr(loc2, env.tl(1, 1)))
	env.newJ(env.in(env.ln(1, 1, env.usd2)))
	list, err := env.svc.ListInventJournals(env.ctx, ledger.InventFilter{Operation: ledger.InventTransferOperation})
	if err != nil || len(list) != 1 || list[0].ID != other.ID {
		t.Errorf("filtered list = %+v, err = %v", list, err)
	}
	if list, err = env.svc.ListInventJournals(env.ctx, ledger.InventFilter{}); err != nil || len(list) != 2 {
		t.Errorf("all journals = %d, err = %v", len(list), err)
	}
}

// Разноска перемещения между складами при одной валюте: кредит счета источника и дебет счета получателя по строкам
// с номенклатурой, своим складом и количеством; остатки переезжают; отмена возвращает все.
func TestPostTransferBetweenLocations(t *testing.T) {
	env := newInventEnv(t)
	loc2 := env.location("WH2")
	env.receive(5, 1500, env.usd2)
	b0, rates, batches := env.snapshot(), env.rates(), env.batchCount()

	in := env.tr(loc2, env.tl(2, 600), env.tl(1, 250))
	in.AmountSum = 12345 // игнорируется
	j := env.postJ(env.newJ(in).ID)
	if env.batchCount() != batches+1 || j.AmountSum != 850 || j.Operation.ID != ledger.InventTransferOperation {
		t.Errorf("batches = %d, amount_sum = %d", env.batchCount(), j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	if b.DateTime != inventDT || b.Notes != "№"+itoa(int64(j.ID))+" transfer" || b.Operation.ID != ledger.InventTransfer || !b.Operation.IsAuto || !b.Posted {
		t.Errorf("batch = %+v", b)
	}
	if want := []string{"ASSET2: -600", "ASSET2: -250", "ASSET: 600", "ASSET: 250"}; !reflect.DeepEqual(lineCodes(b), want) {
		t.Errorf("lines = %v, want %v", lineCodes(b), want)
	}
	wantLines := []struct {
		loc ledger.LocationID
		qty ledger.Quantity
	}{{ledger.LocationID(env.loc), -2}, {ledger.LocationID(env.loc), -1}, {loc2, 2}, {loc2, 1}}
	for i, w := range wantLines {
		l := b.Lines[i]
		if l.Item.ID != env.item || l.Location.ID != w.loc || l.Qty != w.qty || l.Counterparty.ID != 0 {
			t.Errorf("line %d = %+v", i, l)
		}
	}
	if got := env.stockOn(ledger.LocationID(env.loc), env.usd2); got != "2/650" {
		t.Errorf("source stock = %s, want 2/650", got)
	}
	if got := env.stockOn(loc2, env.usd); got != "3/850" {
		t.Errorf("destination stock = %s, want 3/850", got)
	}
	if got := env.rates(); !reflect.DeepEqual(got, rates) {
		t.Errorf("rates changed: %v", got)
	}
	if env.moved(b0, "ASSET2") != -850 || env.moved(b0, "ASSET") != 850 {
		t.Errorf("balances: ASSET2 %d, ASSET %d", env.moved(b0, "ASSET2"), env.moved(b0, "ASSET"))
	}
	// Повторная разноска и изменение разнесенного запрещены.
	if _, vs, err := env.svc.PostInventJournal(env.ctx, j.ID); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", ledger.KeyInventAlreadyPosted}}) {
		t.Errorf("repost: %v, %v", vs, err)
	}
	if _, vs, err := env.svc.UpdateInventJournal(env.ctx, j.ID, in); err != nil || !reflect.DeepEqual(pairsOf(vs), [][2]string{{"id", ledger.KeyInventPosted}}) {
		t.Errorf("update posted: %v, %v", vs, err)
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(ledger.LocationID(env.loc), env.usd2); got != "5/1500" {
		t.Errorf("source stock after unposting = %s", got)
	}
	if got := env.stockOn(loc2, env.usd); got != "0/0" && got != "none" {
		t.Errorf("destination stock after unposting = %s", got)
	}
	if env.moved(b0, "ASSET2") != 0 || env.moved(b0, "ASSET") != 0 || env.batchCount() != batches {
		t.Error("balances or batches changed after unposting")
	}
}

// Перемещение между счетами в одном месте хранения: остаток переходит на другой счет.
func TestPostTransferBetweenAccounts(t *testing.T) {
	env := newInventEnv(t)
	env.receive(4, 1000, env.usd2)
	loc := ledger.LocationID(env.loc)
	j := env.postJ(env.newJ(env.tr(loc, env.tl(3, 750))).ID)
	if got := env.stockOn(loc, env.usd2); got != "1/250" {
		t.Errorf("source stock = %s, want 1/250", got)
	}
	if got := env.stockOn(loc, env.usd); got != "3/750" {
		t.Errorf("destination stock = %s, want 3/750", got)
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(loc, env.usd2); got != "4/1000" {
		t.Errorf("source stock after unposting = %s", got)
	}
}

// Источник и получатель совпадают по «склад + счет»: перемещение разрешено, остатки не меняются.
func TestPostTransferSameSourceAndDestination(t *testing.T) {
	env := newInventEnv(t)
	env.receive(4, 1000, env.usd2)
	loc := ledger.LocationID(env.loc)
	in := env.tr(loc, env.tl(3, 750))
	in.ToAccountID = env.usd2
	j := env.postJ(env.newJ(in).ID)
	if got := env.stockOn(loc, env.usd2); got != "4/1000" {
		t.Errorf("stock = %s, want 4/1000", got)
	}
	if want := []string{"ASSET2: -750", "ASSET2: 750"}; !reflect.DeepEqual(lineCodes(env.batchOf(j.BatchID)), want) {
		t.Errorf("lines = %v", lineCodes(env.batchOf(j.BatchID)))
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(loc, env.usd2); got != "4/1000" {
		t.Errorf("stock after unposting = %s", got)
	}
}

// Разные валюты: сумма получателя раскладывается пропорционально суммам строк (остаток - последней строке), добавляется
// пара торговых проводок, курс выводится из нетто-сумм; остаток получателя ведется в его валюте.
func TestPostTransferTwoCurrencies(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	loc2 := env.location("WH2")
	env.receive(6, 1800, env.usd2)
	b0, rates := env.snapshot(), env.rates()

	in := env.tr(loc2, env.tl(2, 600), env.tl(1, 301))
	in.ToAccountID, in.AmountSum = env.eur, 1000 // 1000 EUR за 901 USD
	j := env.postJ(env.newJ(in).ID)
	if j.AmountSum != 1000 {
		t.Errorf("amount_sum = %d", j.AmountSum)
	}
	b := env.batchOf(j.BatchID)
	// floor(1000 * 600 / 901) = 665, остаток 335 - последней строке.
	want := []string{"ASSET2: -600", "ASSET2: -301", "EUROS: 665", "EUROS: 335", cTradingOf("USD") + ": 901", cTradingOf("EUR") + ": -1000"}
	if !reflect.DeepEqual(lineCodes(b), want) {
		t.Fatalf("lines = %v, want %v", lineCodes(b), want)
	}
	if b.Lines[4].Item.ID != 0 || !b.Lines[4].AccountIsTrading || !b.Lines[5].AccountIsTrading || b.Lines[2].Location.ID != loc2 ||
		b.Lines[2].Qty != 2 || b.Lines[3].Qty != 1 || b.Lines[0].Qty != -2 || b.Lines[1].Qty != -1 {
		t.Errorf("lines = %+v", b.Lines)
	}
	for code, w := range map[string]int64{"ASSET2": -901, "EUROS": 1000, cTradingOf("USD"): 901, cTradingOf("EUR"): -1000, "ASSET": 0} {
		if got := env.moved(b0, code); got != w {
			t.Errorf("balance change of %s = %d, want %d", code, got, w)
		}
	}
	if got := env.stockOn(ledger.LocationID(env.loc), env.usd2); got != "3/899" {
		t.Errorf("source stock = %s, want 3/899", got)
	}
	if got := env.stockOn(loc2, env.eur); got != "3/1000" {
		t.Errorf("destination stock = %s, want 3/1000", got)
	}
	if got := env.ratesSince(rates); !reflect.DeepEqual(got, []string{"20260301101500 EUR/USD 1000/901"}) {
		t.Errorf("new rates = %v", got)
	}
	env.unpostJ(j.ID)
	if got := env.stockOn(ledger.LocationID(env.loc), env.usd2); got != "6/1800" {
		t.Errorf("source stock after unposting = %s", got)
	}
	for _, code := range []string{"ASSET2", "EUROS", cTradingOf("USD"), cTradingOf("EUR")} {
		if got := env.moved(b0, code); got != 0 {
			t.Errorf("balance change of %s after unposting = %d", code, got)
		}
	}
}

// Остатка не хватает на счете источника в месте источника: error.stock_insufficient, ничего не создается.
func TestPostTransferStockInsufficient(t *testing.T) {
	env := newInventEnv(t)
	loc2 := env.location("WH2")
	env.receive(5, 1500, env.usd2)
	for name, in := range map[string]ledger.InventInput{
		"qty too big":    env.tr(loc2, env.tl(6, 100)),
		"amount too big": env.tr(loc2, env.tl(2, 1600)),
		"two lines":      env.tr(loc2, env.tl(3, 100), env.tl(3, 100)),
		"another source account": func() ledger.InventInput {
			x := env.tr(loc2, env.tl(1, 100))
			x.FromAccountID = env.usd
			return x
		}(),
		"another source location": func() ledger.InventInput {
			x := env.tr(loc2, env.tl(1, 100))
			x.FromLocationID = loc2
			return x
		}(),
	} {
		j := env.newJ(in)
		vs := env.woViolations(j.ID)
		if len(vs) != 1 || vs[0].Key != ledger.KeyStockInsufficient || vs[0].Field != "lines" {
			t.Errorf("%s: violations = %+v", name, vs)
		}
	}
	// Весь остаток переезжает целиком.
	j := env.postJ(env.newJ(env.tr(loc2, env.tl(5, 1500))).ID)
	if got := env.stockOn(ledger.LocationID(env.loc), env.usd2); got != "0/0" {
		t.Errorf("source stock = %s, want 0/0", got)
	}
	// Перемещенное уже потрачено - отмена невозможна.
	other := env.location("WH3")
	moved := env.tr(other, env.tl(2, 600))
	moved.FromLocationID, moved.FromAccountID = loc2, env.usd
	env.postJ(env.newJ(moved).ID)
	before := env.invDump()
	if _, vs, err := env.svc.UnpostInventJournal(env.ctx, j.ID); err != nil ||
		!reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", ledger.KeyStockUnpostInsufficient}}) {
		t.Fatalf("unpost: %v, %v", vs, err)
	}
	if env.invDump() != before {
		t.Error("database changed by a rejected unposting")
	}
}

// Нулевые суммы допустимы везде: в строках, в сумме получателя при нулевой сумме строк.
func TestPostTransferZeroAmounts(t *testing.T) {
	env := newInventEnv(t)
	env.ensureEUR()
	loc2 := env.location("WH2")
	env.receive(5, 0, env.usd2)
	// Одна валюта: нулевая сумма строки, количество переезжает.
	j := env.postJ(env.newJ(env.tr(loc2, env.tl(2, 0), env.tl(1, 0))).ID)
	if want := []string{"ASSET2: 0", "ASSET2: 0", "ASSET: 0", "ASSET: 0"}; !reflect.DeepEqual(lineCodes(env.batchOf(j.BatchID)), want) {
		t.Errorf("lines = %v", lineCodes(env.batchOf(j.BatchID)))
	}
	if got := env.stockOn(loc2, env.usd); got != "3/0" {
		t.Errorf("destination stock = %s, want 3/0", got)
	}
	env.unpostJ(j.ID)
	// Разные валюты: сумма получателя без суммы источника допустима при сохранении, вся сумма уходит последней строке;
	// курс при нулевой сумме источника вывести нельзя.
	in := env.tr(loc2, env.tl(2, 0), env.tl(1, 0))
	in.ToAccountID, in.AmountSum = env.eur, 50
	jz := env.newJ(in)
	if vs := env.woViolations(jz.ID); !reflect.DeepEqual(pairsOf(vs), [][2]string{{"lines", "error.batch_rate_sign"}}) {
		t.Errorf("zero source sum, amount_sum 50: %v", pairsOf(vs))
	}
	// Все суммы нулевые, валюты разные: разноска проходит, курс не пишется.
	in.AmountSum = 0
	rates := env.rates()
	jzz := env.postJ(env.newJ(in).ID)
	if want := []string{"ASSET2: 0", "ASSET2: 0", "EUROS: 0", "EUROS: 0", cTradingOf("USD") + ": 0", cTradingOf("EUR") + ": 0"}; !reflect.DeepEqual(lineCodes(env.batchOf(jzz.BatchID)), want) ||
		len(env.ratesSince(rates)) != 0 {
		t.Errorf("lines = %v, new rates = %v", lineCodes(env.batchOf(jzz.BatchID)), env.ratesSince(rates))
	}
}

// Нарушения разноски перемещения: нет торгового счета валюты (поле соответствующей стороны), пустые строки,
// нет места и счетов (данные, записанные в обход сохранения).
func TestPostTransferViolations(t *testing.T) {
	env := newInventEnv(t)
	loc2 := env.location("WH2")
	env.receive(5, 1500, env.usd2)
	// Нет торгового счета EUR (валюта получателя).
	in := env.tr(loc2, env.tl(1, 100))
	in.ToAccountID, in.AmountSum = env.eur, 90
	j := env.newJ(in)
	_, vs, err := env.svc.PostInventJournal(env.ctx, j.ID)
	if err != nil || len(vs) != 1 || vs[0].Field != "to_account_id" || vs[0].Key != ledger.KeyInventTradingAccountMissing ||
		vs[0].Params["currency_id"] != "EUR" {
		t.Errorf("trading missing (destination): %+v, %v", vs, err)
	}
	// Нет торгового счета EUR (валюта источника).
	back := env.tr(loc2, env.tl(1, 100))
	back.FromAccountID, back.FromLocationID, back.ToLocationID, back.AmountSum = env.eur, ledger.LocationID(env.loc), loc2, 100
	jb := env.newJ(back)
	_, vs, err = env.svc.PostInventJournal(env.ctx, jb.ID)
	if err != nil || len(vs) != 1 || vs[0].Field != "from_account_id" || vs[0].Key != ledger.KeyInventTradingAccountMissing {
		t.Errorf("trading missing (source): %+v, %v", vs, err)
	}
	// Журнал без строк.
	empty := env.newJ(env.tr(loc2))
	if got := env.postViolations(empty.ID); !reflect.DeepEqual(got, [][2]string{{"lines", ledger.KeyInventLinesRequired}}) {
		t.Errorf("empty journal: %v", got)
	}
	// Неполная шапка, записанная в обход проверок сохранения.
	if err = env.exec(`UPDATE invent_journal SET to_location_id = NULL, to_account_id = NULL, to_currency_id = NULL WHERE id = ?`,
		int64(empty.ID)); err != nil {
		t.Fatal(err)
	}
	if got := env.postViolations(empty.ID); !reflect.DeepEqual(got, [][2]string{{"lines", ledger.KeyInventLinesRequired},
		{"to_location_id", ledger.KeyInventLocationRequired}, {"to_account_id", ledger.KeyInventPairAccountRequired}}) {
		t.Errorf("incomplete journal: %v", got)
	}
}

// Значения по умолчанию для перемещения не подбираются и не вызывают ошибок.
func TestTransferDefaults(t *testing.T) {
	env := newInventEnv(t)
	cp := env.newCounterparty("CUST")
	d, err := env.svc.ResolveInventDefaults(env.ctx, ledger.InventTransferOperation, cp, ledger.LocationID(env.loc),
		[]ledger.ItemID{env.item, 9999})
	if err != nil || d.PairAccount.ID != 0 || len(d.Items) != 2 || d.Items[0].Item != env.item || d.Items[0].Account.ID != 0 ||
		d.Items[1].Item != 9999 || d.Items[1].Account.ID != 0 {
		t.Errorf("defaults = %+v, err = %v", d, err)
	}
}
