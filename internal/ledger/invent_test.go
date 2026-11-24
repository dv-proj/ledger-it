package ledger

import (
	"reflect"
	"testing"
)

func invAcc(id AccountID, cur CurrencyID) InventAccount {
	return InventAccount{AccountRef: AccountRef{ID: id}, Currency: Currency{ID: cur}}
}

// invJournal строит журнал типа op с парным счетом pair и счетом остатка "N/O" override (нулевой - не задан).
func invJournal(op InventOperationID, pair, override InventAccount, lines ...InventLine) InventJournal {
	from, to := op.PairOverride(pair, override)
	return InventJournal{Operation: InventOperation{ID: op}, FromAccount: from, ToAccount: to, Lines: lines}
}

func TestInventFieldOf(t *testing.T) {
	// Две строки журнала: проводки 0 (парный счет), 1-2 (строки), 3-4 (торговые).
	lines := []InventLine{{}, {}}
	type tcase struct{ income, incomeOverride, writeoff, writeoffOverride string }
	for field, want := range map[string]tcase{
		"lines[0].counterparty_id": {"counterparty_id", "counterparty_id", "counterparty_id", "counterparty_id"},
		"lines[0].account_id":      {"from_account_id", "from_account_id", "to_account_id", "to_account_id"},
		"lines[1].counterparty_id": {"lines[0].account_id", "to_account_id", "lines[0].account_id", "from_account_id"},
		"lines[2].account_id":      {"lines[1].account_id", "to_account_id", "lines[1].account_id", "from_account_id"},
		"lines[3].account_id":      {"from_account_id", "from_account_id", "to_account_id", "to_account_id"},
		"lines[4].account_id":      {"lines", "to_account_id", "lines", "from_account_id"},
		"lines[7].account_id":      {},
		"lines":                    {},
		"id":                       {},
		"lines[x].account_id":      {},
		"lines[1]":                 {},
	} {
		for name, j := range map[string]InventJournal{
			"income":            invJournal("income", invAcc(1, "EUR"), InventAccount{}, lines...),
			"income override":   invJournal("income", invAcc(1, "EUR"), invAcc(2, "USD"), lines...),
			"writeoff":          invJournal("writeoff", invAcc(1, "EUR"), InventAccount{}, lines...),
			"writeoff override": invJournal("writeoff", invAcc(1, "EUR"), invAcc(2, "USD"), lines...),
		} {
			exp := map[string]string{"income": want.income, "income override": want.incomeOverride,
				"writeoff": want.writeoff, "writeoff override": want.writeoffOverride}[name]
			if got := InventFieldOf(Violation{Field: field}, j); got != exp {
				t.Errorf("%s: InventFieldOf(%q) = %q, want %q", name, field, got, exp)
			}
		}
	}
}

func TestInventAmountSum(t *testing.T) {
	line := func(acc InventAccount, amount Amount) InventLine { return InventLine{Account: acc, Amount: amount} }
	usd, eur := invAcc(1, "USD"), invAcc(2, "EUR")
	for name, tc := range map[string]struct {
		pair  InventAccount
		lines []InventLine
		want  Amount
	}{
		"same":       {usd, []InventLine{line(usd, 3), line(usd, 4)}, 7},
		"different":  {eur, []InventLine{line(usd, 3), line(usd, 4)}, 99},
		"mixed":      {usd, []InventLine{line(usd, 3), line(eur, 4)}, 99},
		"no pair":    {InventAccount{}, []InventLine{line(usd, 3)}, 99},
		"no account": {usd, []InventLine{line(usd, 3), line(InventAccount{}, 4)}, 99},
		"no lines":   {usd, nil, 99},
	} {
		if got, err := InventAmountSum(tc.pair, tc.lines, 99); err != nil || got != tc.want {
			t.Errorf("%s: got %d, %v, want %d", name, got, err, tc.want)
		}
	}
	if _, err := InventAmountSum(usd, []InventLine{line(usd, 1<<62), line(usd, 1<<62), line(usd, 1<<62)}, 0); err == nil {
		t.Error("overflow must be an error")
	}
}

func TestInventLinesBuild(t *testing.T) {
	j := InventJournal{Counterparty: CounterpartyRef{ID: 5}, ToLocation: LocationRef{ID: 3}, FromAccount: invAcc(1, "EUR"),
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
	if got := InventOperations(); !reflect.DeepEqual(got, []InventOperationID{"income", "transfer", "correction", "writeoff"}) {
		t.Errorf("operations = %v", got)
	}
	for op, want := range map[InventOperationID]struct {
		sort   int
		ledger OperationID
		key    string
	}{
		InventIncomeOperation:     {100, InventIncome, "invent_operation.income"},
		InventTransferOperation:   {300, InventTransfer, "invent_operation.transfer"},
		InventCorrectionOperation: {400, InventCorrection, "invent_operation.correction"},
		InventWriteoffOperation:   {500, InventWriteoff, "invent_operation.writeoff"},
		"unknown":                 {0, "", "invent_operation.unknown"},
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
		FromLocation: LocationRef{ID: 3}, ToAccount: invAcc(1, "EUR"),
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
	// Поступление: те же данные с зеркальными полями шапки.
	j.Operation.ID = InventIncomeOperation
	j.ToLocation, j.FromLocation, j.FromAccount, j.ToAccount = j.FromLocation, LocationRef{}, j.ToAccount, InventAccount{}
	if got = InventLines(j, same, 0, 0); got[0].Amount != -100 || got[1].Amount != 100 || got[1].Qty != 2 || got[1].LocationID != 3 {
		t.Errorf("income lines = %+v", got)
	}
}

// Правила разноски списания: нулевая сумма строки допустима, но сумма строк должна быть положительной; поступление
// по-прежнему требует положительную сумму каждой строки.
func TestInventPostViolationsWriteoff(t *testing.T) {
	line := func(qty Quantity, amount Amount) InventLine {
		return InventLine{Item: LineItem{ID: 8}, Qty: qty, Amount: amount, Account: invAcc(2, "USD")}
	}
	journal := func(op InventOperationID, pair InventAccount, sum Amount, lines ...InventLine) InventJournal {
		j := invJournal(op, pair, InventAccount{}, lines...)
		j.AmountSum = sum
		return j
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
	in := InventInput{DateTime: 20260101000000, OperationID: InventWriteoffOperation, FromLocationID: 1,
		Lines: []InventLineInput{{ItemID: 1, Qty: 1, Amount: 0}, {ItemID: 1, Qty: 1, Amount: -1}}}
	vs := InventInputViolations(in)
	if len(vs) != 1 || vs[0].Field != "lines[1].amount" || vs[0].Key != KeyInventAmountInvalid {
		t.Errorf("violations = %+v", vs)
	}
}

// Правила "N/O": пусто - действуют счета строк; значение - действующий счет всех строк (счет самой строки не
// меняется, валюта строки - валюта этого счета); нарушения привязаны к полям по операции.
func TestInventOverride(t *testing.T) {
	line := func(acc InventAccount, amount Amount) InventLine {
		return InventLine{Item: LineItem{ID: 8}, Qty: 1, Amount: amount, Account: acc}
	}
	pairs := func(vs []Violation) [][2]string {
		var res [][2]string
		for _, v := range vs {
			res = append(res, [2]string{v.Field, v.Key})
		}
		return res
	}
	usd, usd2, eur, none := invAcc(1, "USD"), invAcc(2, "USD"), invAcc(3, "EUR"), InventAccount{}
	for _, op := range []InventOperationID{InventIncomeOperation, InventWriteoffOperation} {
		pairField, overField := op.PairAccountField(), op.OverrideAccountField()
		for name, tc := range map[string]struct {
			j    InventJournal
			want [][2]string
		}{
			"no override, mixed lines":      {invJournal(op, usd, none, line(usd2, 10), line(eur, 10)), [][2]string{{"lines", KeyInventLinesCurrencyMixed}}},
			"override fixes mixed lines":    {invJournal(op, usd, usd2, line(usd2, 10), line(eur, 10)), nil},
			"override replaces no account":  {invJournal(op, usd, usd2, line(none, 10)), nil},
			"no override, no line account":  {invJournal(op, usd, none, line(none, 10)), [][2]string{{"lines[0].account_id", KeyInventLineAccountRequired}}},
			"override equals pair":          {invJournal(op, usd, usd, line(usd2, 10)), [][2]string{{overField, KeyInventAccountsSame}}},
			"line equals pair, override":    {invJournal(op, usd, usd2, line(usd, 10)), nil},
			"line equals pair, no override": {invJournal(op, usd, none, line(usd, 10)), [][2]string{{"lines[0].account_id", KeyInventAccountsSame}}},
			"override currency differs":     {invJournal(op, eur, usd2, line(usd, 10)), [][2]string{{"amount_sum", KeyInventAmountSumRequired}}},
			"no pair":                       {invJournal(op, none, usd2, line(usd, 10)), [][2]string{{pairField, KeyInventPairAccountRequired}}},
		} {
			if _, vs := InventPostViolations(tc.j); !reflect.DeepEqual(pairs(vs), tc.want) {
				t.Errorf("%s %s: violations = %v, want %v", op, name, pairs(vs), tc.want)
			}
		}
		// План: валюта строк - валюта счета "N/O", поля торговых нарушений - счет "N/O".
		j := invJournal(op, eur, usd2, line(usd, 10), line(none, 20))
		j.AmountSum = 25
		plan, vs := InventPostViolations(j)
		if len(vs) != 0 || plan.SameCurrency || plan.PairCurrency != "EUR" || plan.LinesCurrency != "USD" || plan.LinesSum != 30 ||
			plan.PairField != pairField || plan.LinesField != overField {
			t.Errorf("%s plan = %+v, violations %v", op, plan, vs)
		}
		// Проводки идут на счет "N/O"; счета самих строк журнала не меняются.
		got := InventLines(j, plan, 10, 20)
		if len(got) != 5 || got[1].AccountID != 2 || got[2].AccountID != 2 || got[0].AccountID != 3 {
			t.Errorf("%s lines = %+v", op, got)
		}
		if j.Lines[0].Account.ID != 1 || j.Lines[1].Account.ID != 0 {
			t.Errorf("%s: journal lines were changed: %+v", op, j.Lines)
		}
	}
}

// Операция определяет поля шапки: место хранения обязательно, неиспользуемое место хранения должно быть пустым.
func TestInventInputUnusedFields(t *testing.T) {
	pairs := func(vs []Violation) [][2]string {
		var res [][2]string
		for _, v := range vs {
			res = append(res, [2]string{v.Field, v.Key})
		}
		return res
	}
	base := InventInput{DateTime: 20260101000000}
	for name, tc := range map[string]struct {
		mod  func(in *InventInput)
		want [][2]string
	}{
		"income ok":          {func(in *InventInput) { in.OperationID, in.ToLocationID = "income", 1 }, nil},
		"income location":    {func(in *InventInput) { in.OperationID = "income" }, [][2]string{{"to_location_id", KeyInventLocationRequired}}},
		"income from":        {func(in *InventInput) { in.OperationID, in.ToLocationID, in.FromLocationID = "income", 1, 2 }, [][2]string{{"from_location_id", KeyInventFieldUnused}}},
		"income wrong place": {func(in *InventInput) { in.OperationID, in.FromLocationID = "income", 1 }, [][2]string{{"to_location_id", KeyInventLocationRequired}, {"from_location_id", KeyInventFieldUnused}}},
		"writeoff ok":        {func(in *InventInput) { in.OperationID, in.FromLocationID = "writeoff", 1 }, nil},
		"writeoff location":  {func(in *InventInput) { in.OperationID = "writeoff" }, [][2]string{{"from_location_id", KeyInventLocationRequired}}},
		"writeoff to":        {func(in *InventInput) { in.OperationID, in.FromLocationID, in.ToLocationID = "writeoff", 1, 2 }, [][2]string{{"to_location_id", KeyInventFieldUnused}}},
	} {
		in := base
		tc.mod(&in)
		if got := pairs(InventInputViolations(in)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, tc.want)
		}
	}
}

// Способ хранения знака типов операций: поступление - как есть, списание - с инверсией; неизвестный тип - как есть.
func TestInventOperationSignMode(t *testing.T) {
	for op, want := range map[InventOperationID]struct {
		mode   InventSignMode
		factor int64
	}{
		InventIncomeOperation:   {InventSignPositive, 1},
		InventWriteoffOperation: {InventSignNegative, -1},
		"unknown":               {InventSignPositive, 1},
	} {
		if op.SignMode() != want.mode || op.SignMode().Factor() != want.factor {
			t.Errorf("%s: mode = %s, factor = %d", op, op.SignMode(), op.SignMode().Factor())
		}
	}
	if InventSignSigned.Factor() != 1 {
		t.Error("signed values are stored as is")
	}
}
