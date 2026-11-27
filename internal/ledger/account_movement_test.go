package ledger

import (
	"math"
	"reflect"
	"testing"
)

// amLine возвращает строку документа с корр. счетом id в валюте cur.
func amLine(id AccountID, cur CurrencyID, amount Amount, cp CounterpartyID, note string) AccountMovementLine {
	return AccountMovementLine{Account: purchAcc(id, cur), Amount: amount, Counterparty: CounterpartyRef{ID: cp}, Note: note}
}

func TestAccountMovementInputViolations(t *testing.T) {
	ok := AccountMovementInput{DateTime: 20260301101500, AccountID: 1,
		Lines: []AccountMovementLineInput{{Amount: 100}, {AccountID: 2, Amount: -50}}}
	if vs := AccountMovementInputViolations(ok); len(vs) != 0 {
		t.Errorf("valid input: %v", vs)
	}
	bad := AccountMovementInput{DateTime: 1, Lines: []AccountMovementLineInput{{Amount: 0}, {Amount: math.MaxInt64}, {Amount: 1}}}
	want := [][2]string{{"date_time", KeyAccountMovementDateInvalid}, {"account_id", KeyAccountMovementAccountRequired},
		{"lines[0].amount", KeyAccountMovementAmountRequired}, {"lines[2].amount", KeyAccountMovementAmountInvalid}}
	if got := purchKeys(AccountMovementInputViolations(bad)); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	// Расход по модулю не превышает MaxInt64.
	neg := AccountMovementInput{DateTime: 20260301101500, AccountID: 1, Lines: []AccountMovementLineInput{{Amount: math.MinInt64 + 1}, {Amount: -1}}}
	if got := purchKeys(AccountMovementInputViolations(neg)); !reflect.DeepEqual(got, [][2]string{{"lines[1].amount", KeyAccountMovementAmountInvalid}}) {
		t.Errorf("expense overflow = %v", got)
	}
}

func TestAccountMovementTotals(t *testing.T) {
	doc := AccountMovementTable{Lines: []AccountMovementLine{{Amount: 300}, {Amount: -50}, {Amount: -70}, {Amount: 20}}}
	got, err := doc.Totals()
	if want := (AccountMovementTotals{Income: 320, Expense: 120, Saldo: 200}); err != nil || got != want {
		t.Errorf("totals = %+v, %v, want %+v", got, err, want)
	}
	if got, err = (AccountMovementTable{}).Totals(); err != nil || got != (AccountMovementTotals{}) {
		t.Errorf("empty totals = %+v, %v", got, err)
	}
	if _, err = (AccountMovementTable{Lines: []AccountMovementLine{{Amount: math.MaxInt64}, {Amount: 1}}}).Totals(); err == nil {
		t.Error("overflow must be an error")
	}
}

func TestAccountMovementLineAccountViolations(t *testing.T) {
	header := purchAcc(1, "USD")
	cases := []struct {
		name string
		line InventAccount
		want [][2]string
	}{
		{"empty", InventAccount{}, [][2]string{}},
		{"same currency", purchAcc(2, "USD"), [][2]string{}},
		{"header account", purchAcc(1, "USD"), [][2]string{{"lines[3].account_id", KeyAccountMovementAccountSame}}},
		{"other currency", purchAcc(2, "EUR"), [][2]string{{"lines[3].account_id", KeyAccountMovementCurrencyMismatch}}},
	}
	for _, c := range cases {
		vs := AccountMovementLineAccountViolations(3, header, c.line)
		if got := purchKeys(vs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	vs := AccountMovementLineAccountViolations(0, header, purchAcc(2, "EUR"))
	if p := vs[0].Params; p["currency"] != "EUR" || p["header_currency"] != "USD" || p["id"] != "2" {
		t.Errorf("params = %v", p)
	}
	if vs := AccountMovementLineAccountViolations(0, InventAccount{}, purchAcc(2, "EUR")); len(vs) != 0 {
		t.Errorf("no header: %v", vs)
	}
}

func TestAccountMovementMoneyIncomeViolations(t *testing.T) {
	cases := []struct {
		name   string
		id     AccountID
		amount Amount
		money  bool
		want   [][2]string
	}{
		{"income from a money account", 2, 100, true, [][2]string{{"lines[3].account_id", KeyAccountMovementMoneyIncome}}},
		{"expense to a money account", 2, -100, true, [][2]string{}},
		{"income from another account", 2, 100, false, [][2]string{}},
		{"zero amount", 2, 0, true, [][2]string{}},
		{"empty account", 0, 100, true, [][2]string{}},
	}
	for _, c := range cases {
		vs := AccountMovementMoneyIncomeViolations(3, c.id, c.amount, c.money)
		if got := purchKeys(vs); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if len(vs) > 0 && vs[0].Params["id"] != "2" {
			t.Errorf("%s: params = %v", c.name, vs[0].Params)
		}
	}
}

// amAccounts - счета 1 (шапка, по контрагентам, по умолчанию 7), 2 (по контрагентам, по умолчанию 8), 3 (по
// контрагентам, без умолчания), 4 (не по контрагентам, по умолчанию 9).
func amAccounts() AccountMovementPostAccounts {
	return AccountMovementPostAccounts{
		CounterpartyRequired: map[AccountID]bool{1: true, 2: true, 3: true, 4: false},
		DefaultCounterparty:  map[AccountID]CounterpartyID{1: 7, 2: 8, 4: 9}}
}

func TestAccountMovementPostViolations(t *testing.T) {
	doc := AccountMovementTable{ID: 5, Account: purchAcc(1, "USD"), Lines: []AccountMovementLine{
		amLine(2, "USD", 100, 0, ""), amLine(3, "USD", -10, 6, ""), amLine(4, "USD", 5, 0, "")}}
	if vs := AccountMovementPostViolations(doc, amAccounts()); len(vs) != 0 {
		t.Errorf("valid document: %v", vs)
	}
	bad := AccountMovementTable{Account: purchAcc(1, "USD"), Lines: []AccountMovementLine{
		{Amount: 1}, amLine(3, "USD", -10, 0, ""), amLine(1, "USD", 5, 0, ""), amLine(2, "EUR", 5, 0, "")}}
	want := [][2]string{{"lines[0].account_id", KeyAccountMovementLineAccountRequired},
		{"lines[1].counterparty_id", KeyAccountMovementCounterpartyRequired},
		{"lines[2].account_id", KeyAccountMovementAccountSame}, {"lines[3].account_id", KeyAccountMovementCurrencyMismatch}}
	if got := purchKeys(AccountMovementPostViolations(bad, amAccounts())); !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	empty := AccountMovementTable{}
	want = [][2]string{{"account_id", KeyAccountMovementAccountRequired}, {"lines", KeyAccountMovementLinesRequired}}
	if got := purchKeys(AccountMovementPostViolations(empty, amAccounts())); !reflect.DeepEqual(got, want) {
		t.Errorf("empty = %v, want %v", got, want)
	}
	// Корр. счет 2 денежный: приход с него - нарушение, расход на него допустим; признак счета шапки не важен.
	money := amAccounts()
	money.Money = map[AccountID]bool{1: true, 2: true}
	want = [][2]string{{"lines[0].account_id", KeyAccountMovementMoneyIncome}}
	if got := purchKeys(AccountMovementPostViolations(doc, money)); !reflect.DeepEqual(got, want) {
		t.Errorf("money income = %v, want %v", got, want)
	}
	expense := AccountMovementTable{Account: purchAcc(1, "USD"), Lines: []AccountMovementLine{amLine(2, "USD", -100, 0, "")}}
	if vs := AccountMovementPostViolations(expense, money); len(vs) != 0 {
		t.Errorf("expense to a money account: %v", vs)
	}
	// Счет шапки по контрагентам без контрагента по умолчанию.
	acc := amAccounts()
	delete(acc.DefaultCounterparty, 1)
	want = [][2]string{{"account_id", KeyAccountMovementAccountCounterpartyRequired}}
	if got := purchKeys(AccountMovementPostViolations(doc, acc)); !reflect.DeepEqual(got, want) {
		t.Errorf("header counterparty = %v, want %v", got, want)
	}
}

func TestAccountMovementLines(t *testing.T) {
	doc := AccountMovementTable{ID: 5, Account: purchAcc(1, "USD"), Lines: []AccountMovementLine{
		amLine(2, "USD", 100, 0, "in"), amLine(3, "USD", -10, 6, "out"), amLine(4, "USD", 5, 6, "")}}
	want := []BatchLineInput{
		// Контрагент строки не выбран - по умолчанию корр. счета; у шапки - по умолчанию счета шапки.
		{AccountID: 2, Amount: -100, CounterpartyID: 8, Note: "in"}, {AccountID: 1, Amount: 100, CounterpartyID: 7, Note: "in"},
		{AccountID: 3, Amount: 10, CounterpartyID: 6, Note: "out"}, {AccountID: 1, Amount: -10, CounterpartyID: 7, Note: "out"},
		// Счет не ведется по контрагентам: контрагент строки в проводку не ставится.
		{AccountID: 4, Amount: -5}, {AccountID: 1, Amount: 5, CounterpartyID: 7}}
	if got := AccountMovementLines(doc, amAccounts()); !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %+v, want %+v", got, want)
	}
	acc := amAccounts()
	acc.CounterpartyRequired[1] = false
	if got := AccountMovementLines(doc, acc); got[1].CounterpartyID != 0 {
		t.Errorf("header not kept by counterparties: %+v", got[1])
	}
}

func TestAccountMovementFieldOf(t *testing.T) {
	cases := map[string]string{
		"lines[0].account_id":      "lines[0].account_id",
		"lines[1].account_id":      "account_id",
		"lines[4].counterparty_id": "lines[2].counterparty_id",
		"lines[5].counterparty_id": "account_id",
		"lines[2].amount":          "lines[1].amount",
		"date_time":                "date_time",
		"lines[x].amount":          "lines[x].amount",
	}
	for in, want := range cases {
		if got := AccountMovementFieldOf(Violation{Field: in, Key: "k"}); got.Field != want || got.Key != "k" {
			t.Errorf("%s -> %+v, want %s", in, got, want)
		}
	}
}

func TestAccountMovementOperation(t *testing.T) {
	if AccountMovement != "account_movement" || !AccountMovement.IsAuto() || AccountMovement.NameKey() != "operation.account_movement" {
		t.Errorf("operation = %q", AccountMovement)
	}
}

func TestStoredLinesKeepNoteOnlyLine(t *testing.T) {
	in := BatchInput{Lines: []BatchLineInput{{}, {Note: "memo"}}}
	if got := in.StoredLines(); len(got) != 1 || got[0].Index != 1 || got[0].Note != "memo" {
		t.Errorf("stored = %+v", got)
	}
}
