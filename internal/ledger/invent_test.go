package ledger

import (
	"reflect"
	"testing"
)

func invAcc(id AccountID, cur CurrencyID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id}, Currency: Currency{ID: cur}}
}

func TestInventFieldOf(t *testing.T) {
	const n = 2 // две строки журнала: проводки 0 (шапка), 1-2 (строки), 3-4 (торговые)
	for field, want := range map[string]string{
		"lines[0].counterparty_id": "counterparty_id",
		"lines[0].account_id":      "header_account_id",
		"lines[1].counterparty_id": "lines[0].account_id",
		"lines[2].account_id":      "lines[1].account_id",
		"lines[3].account_id":      "header_account_id",
		"lines[4].account_id":      "lines",
		"lines[7].account_id":      "",
		"lines":                    "",
		"id":                       "",
		"lines[x].account_id":      "",
		"lines[1]":                 "",
	} {
		if got := InventFieldOf(Violation{Field: field}, n); got != want {
			t.Errorf("InventFieldOf(%q) = %q, want %q", field, got, want)
		}
	}
}

func TestInventAmountSum(t *testing.T) {
	line := func(acc InventAccount, amount Amount) InventLine { return InventLine{Account: acc, Amount: amount} }
	usd, eur := invAcc(1, "USD"), invAcc(2, "EUR")
	for name, tc := range map[string]struct {
		header InventAccount
		lines  []InventLine
		want   Amount
	}{
		"same":       {usd, []InventLine{line(usd, 3), line(usd, 4)}, 7},
		"different":  {eur, []InventLine{line(usd, 3), line(usd, 4)}, 99},
		"mixed":      {usd, []InventLine{line(usd, 3), line(eur, 4)}, 99},
		"no header":  {InventAccount{}, []InventLine{line(usd, 3)}, 99},
		"no account": {usd, []InventLine{line(usd, 3), line(InventAccount{}, 4)}, 99},
		"no lines":   {usd, nil, 99},
	} {
		if got, err := InventAmountSum(tc.header, tc.lines, 99); err != nil || got != tc.want {
			t.Errorf("%s: got %d, %v, want %d", name, got, err, tc.want)
		}
	}
	if _, err := InventAmountSum(usd, []InventLine{line(usd, 1<<62), line(usd, 1<<62), line(usd, 1<<62)}, 0); err == nil {
		t.Error("overflow must be an error")
	}
}

func TestInventLinesBuild(t *testing.T) {
	j := InventJournal{Counterparty: CounterpartyRef{ID: 5}, Location: LocationRef{ID: 3}, HeaderAccount: invAcc(1, "EUR"),
		Lines: []InventLine{{Item: LineItem{ID: 8}, Qty: 2, Amount: 100, Account: invAcc(2, "USD")},
			{Item: LineItem{ID: 9}, Qty: 1, Amount: 50, Account: invAcc(2, "USD")}}}
	same := InventPostPlan{SameCurrency: true, AmountSum: 150, LinesSum: 150}
	if got := InventLines(j, same, 0, 0); !reflect.DeepEqual(got, []BatchLineInput{
		{AccountID: 1, Amount: -150, CounterpartyID: 5},
		{AccountID: 2, Amount: 100, ItemID: 8, LocationID: 3, Qty: 2},
		{AccountID: 2, Amount: 50, ItemID: 9, LocationID: 3, Qty: 1}}) {
		t.Errorf("same currency lines = %+v", got)
	}
	diff := InventPostPlan{AmountSum: 130, LinesSum: 150}
	got := InventLines(j, diff, 10, 20)
	if len(got) != 5 || got[3] != (BatchLineInput{AccountID: 10, Amount: 130}) || got[4] != (BatchLineInput{AccountID: 20, Amount: -150}) ||
		got[0].Amount != -130 {
		t.Errorf("two currencies lines = %+v", got)
	}
}

// Типы складских операций: порядок, sort_order и тип операции главной книги.
func TestInventOperationTypes(t *testing.T) {
	if got := InventOperations(); !reflect.DeepEqual(got, []InventOperationID{"income", "writeoff"}) {
		t.Errorf("operations = %v", got)
	}
	for op, want := range map[InventOperationID]struct {
		sort   int
		ledger OperationID
		key    string
	}{
		InventIncomeOperation:   {100, InventIncome, "invent_operation.income"},
		InventWriteoffOperation: {500, InventWriteoff, "invent_operation.writeoff"},
		"unknown":               {0, "", "invent_operation.unknown"},
	} {
		if op.SortOrder() != want.sort || op.LedgerOperation() != want.ledger || op.NameKey() != want.key {
			t.Errorf("%s: sort %d, ledger %q, key %q", op, op.SortOrder(), op.LedgerOperation(), op.NameKey())
		}
	}
	if InventWriteoff != "invent_writeoff" || !InventWriteoff.IsAuto() || InventWriteoff.NameKey() != "operation.invent_writeoff" {
		t.Errorf("invent_writeoff = %q, auto %v", InventWriteoff, InventWriteoff.IsAuto())
	}
}

// Проводки списания зеркальны поступлению: дебет шапки, кредит строк с отрицательным количеством, торговые
// проводки наоборот.
func TestInventLinesWriteoff(t *testing.T) {
	j := InventJournal{Operation: InventOperation{ID: InventWriteoffOperation}, Counterparty: CounterpartyRef{ID: 5},
		Location: LocationRef{ID: 3}, HeaderAccount: invAcc(1, "EUR"),
		Lines: []InventLine{{Item: LineItem{ID: 8}, Qty: 2, Amount: 100, Account: invAcc(2, "USD")},
			{Item: LineItem{ID: 9}, Qty: 1, Amount: 0, Account: invAcc(2, "USD")}}}
	same := InventPostPlan{SameCurrency: true, AmountSum: 100, LinesSum: 100}
	if got := InventLines(j, same, 0, 0); !reflect.DeepEqual(got, []BatchLineInput{
		{AccountID: 1, Amount: 100, CounterpartyID: 5},
		{AccountID: 2, Amount: -100, ItemID: 8, LocationID: 3, Qty: -2},
		{AccountID: 2, Amount: 0, ItemID: 9, LocationID: 3, Qty: -1}}) {
		t.Errorf("same currency lines = %+v", got)
	}
	diff := InventPostPlan{AmountSum: 90, LinesSum: 100}
	got := InventLines(j, diff, 10, 20)
	if len(got) != 5 || got[0].Amount != 90 || got[3] != (BatchLineInput{AccountID: 10, Amount: -90}) ||
		got[4] != (BatchLineInput{AccountID: 20, Amount: 100}) {
		t.Errorf("two currencies lines = %+v", got)
	}
	// Проводки балансируются в каждой валюте.
	var eur, usd Amount
	for i, l := range got {
		if i == 0 || i == 3 {
			eur += l.Amount
		} else {
			usd += l.Amount
		}
	}
	if eur != 0 || usd != 0 {
		t.Errorf("unbalanced: EUR %d, USD %d", eur, usd)
	}
	// Поступление не изменилось: тот же журнал с типом income.
	j.Operation.ID = InventIncomeOperation
	if got = InventLines(j, same, 0, 0); got[0].Amount != -100 || got[1].Amount != 100 || got[1].Qty != 2 {
		t.Errorf("income lines = %+v", got)
	}
}

// Правила разноски списания: нулевая сумма строки допустима, но сумма строк должна быть положительной; поступление
// по-прежнему требует положительную сумму каждой строки.
func TestInventPostViolationsWriteoff(t *testing.T) {
	line := func(qty Quantity, amount Amount) InventLine {
		return InventLine{Item: LineItem{ID: 8}, Qty: qty, Amount: amount, Account: invAcc(2, "USD")}
	}
	journal := func(op InventOperationID, header InventAccount, sum Amount, lines ...InventLine) InventJournal {
		return InventJournal{Operation: InventOperation{ID: op}, HeaderAccount: header, AmountSum: sum, Lines: lines}
	}
	pairs := func(vs []Violation) [][2]string {
		var res [][2]string
		for _, v := range vs {
			res = append(res, [2]string{v.Field, v.Key})
		}
		return res
	}
	usd, eur := invAcc(1, "USD"), invAcc(3, "EUR")
	for name, tc := range map[string]struct {
		j    InventJournal
		want [][2]string
	}{
		"writeoff zero line with other":   {journal("writeoff", usd, 0, line(1, 100), line(1, 0)), nil},
		"writeoff zero sum":               {journal("writeoff", usd, 0, line(1, 0)), nil},
		"writeoff zero sum, two currency": {journal("writeoff", eur, 50, line(1, 0)), nil},
		"writeoff negative qty":           {journal("writeoff", usd, 0, line(-1, 100)), [][2]string{{"lines[0].qty", KeyInventQtyInvalid}}},
		"writeoff negative amount":        {journal("writeoff", usd, 0, line(1, -5), line(1, 100)), [][2]string{{"lines[0].amount", KeyInventAmountInvalid}}},
		"writeoff amount_sum required":    {journal("writeoff", eur, 0, line(1, 100)), [][2]string{{"amount_sum", KeyInventAmountSumRequired}}},
		"writeoff same account":           {journal("writeoff", invAcc(2, "USD"), 0, line(1, 100)), [][2]string{{"lines[0].account_id", KeyInventAccountsSame}}},
		"writeoff ok":                     {journal("writeoff", eur, 50, line(1, 100)), nil},
		"income zero amount":              {journal("income", usd, 0, line(1, 0)), nil},
		"income default operation":        {journal("", usd, 0, line(1, 0)), nil},
		"income negative amount":          {journal("income", usd, 0, line(1, -1)), [][2]string{{"lines[0].amount", KeyInventAmountInvalid}}},
		"income ok":                       {journal("income", usd, 0, line(1, 100)), nil},
	} {
		plan, vs := InventPostViolations(tc.j)
		if got := pairs(vs); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
		if name == "writeoff ok" && (plan.SameCurrency || plan.LinesSum != 100 || plan.AmountSum != 50) {
			t.Errorf("plan = %+v", plan)
		}
	}
}

// Фильтр и сохранение: нулевые суммы строк допустимы при сохранении, отрицательные - нет.
func TestInventInputViolationsWriteoff(t *testing.T) {
	in := InventInput{DateTime: 20260101000000, OperationID: InventWriteoffOperation, LocationID: 1,
		Lines: []InventLineInput{{ItemID: 1, Qty: 1, Amount: 0}, {ItemID: 1, Qty: 1, Amount: -1}}}
	vs := InventInputViolations(in)
	if len(vs) != 1 || vs[0].Field != "lines[1].amount" || vs[0].Key != KeyInventAmountInvalid {
		t.Errorf("violations = %+v", vs)
	}
}
