package ledger

import (
	"math/big"
	"slices"
)

// Корректировка остатков - объединение поступления (излишек) и списания (недостача) в одном месте хранения.
// Значения строк (qty, amount) и amount_sum вводятся и хранятся со своим знаком. Направление строки: излишек, если
// qty > 0 или amount > 0; недостача, если qty < 0 или amount < 0; строка с нулями в обоих полях хранится, но при
// разноске игнорируется. Парные счета: from_account - излишков (кредит), to_account - недостач (дебет).

// oppositeSigns сообщает, что количество и сумма имеют противоположные знаки (нули знаку не противоречат).
func oppositeSigns(qty Quantity, amount Amount) bool {
	return (qty > 0 && amount < 0) || (qty < 0 && amount > 0)
}

// correctionEffective сообщает, что строка корректировки действующая: количество или сумма не нулевые.
func correctionEffective(l InventLine) bool { return l.Qty != 0 || l.Amount != 0 }

// correctionSurplus сообщает, что строка корректировки - излишек.
func correctionSurplus(l InventLine) bool { return l.Qty > 0 || l.Amount > 0 }

// correctionShortage сообщает, что строка корректировки - недостача.
func correctionShortage(l InventLine) bool { return l.Qty < 0 || l.Amount < 0 }

// correctionDirections возвращает номера действующих строк корректировки и признаки того, что среди них есть излишки
// и недостачи.
func correctionDirections(lines []InventLine) (effective []int, hasSurplus, hasShortage bool) {
	for i, l := range lines {
		if !correctionEffective(l) {
			continue
		}
		effective = append(effective, i)
		hasSurplus = hasSurplus || correctionSurplus(l)
		hasShortage = hasShortage || correctionShortage(l)
	}
	return effective, hasSurplus, hasShortage
}

// correctionPair возвращает поле и счет парного счета корректировки, по которому определяется валюта пары: счет
// направления, строки которого есть (излишки - первым), иначе любой заданный; пустой счет - если ни один не задан.
func (j InventJournal) correctionPair(hasSurplus, hasShortage bool) (string, InventAccount) {
	switch {
	case hasSurplus && j.FromAccount.ID != 0:
		return FieldInventFromAccount, j.FromAccount
	case hasShortage && j.ToAccount.ID != 0:
		return FieldInventToAccount, j.ToAccount
	case j.FromAccount.ID != 0:
		return FieldInventFromAccount, j.FromAccount
	case j.ToAccount.ID != 0:
		return FieldInventToAccount, j.ToAccount
	}
	return FieldInventFromAccount, InventAccount{}
}

// InventCorrectionAccountViolations проверяет парные счета корректировки: если заданы оба, их валюты совпадают
// (нарушение - по одному на каждое поле счета). Незаданные счета нарушений не дают (их обязательность проверяется
// при разноске и зависит от направлений строк).
func InventCorrectionAccountViolations(from, to InventAccount) []Violation {
	if from.ID == 0 || to.ID == 0 || from.Currency.ID == to.Currency.ID {
		return nil
	}
	cur := []CurrencyID{from.Currency.ID, to.Currency.ID}
	slices.Sort(cur)
	return []Violation{InventPairCurrencyMismatch(FieldInventFromAccount, cur), InventPairCurrencyMismatch(FieldInventToAccount, cur)}
}

// inventCorrectionInputViolations проверяет шапку корректировки без БД: место хранения (from_location_id)
// обязательно, второе место пусто либо равно первому.
func inventCorrectionInputViolations(in InventInput) []Violation {
	var vs []Violation
	if in.FromLocationID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventFromLocation))
	}
	if in.ToLocationID != 0 && in.ToLocationID != in.FromLocationID {
		vs = append(vs, InventLocationMismatch(FieldInventToLocation))
	}
	return vs
}

// InventCorrectionPairSums распределяет amount_sum (в валюте парных счетов, со знаком) между парными проводками
// излишков и недостач при разных валютах пары и строк: сумма излишков в валюте строк surplus и недостач shortage (оба
// неотрицательные, нетто surplus - shortage не нулевое и по знаку равно amount_sum). Сумма парной проводки излишков -
// floor(|amount_sum| * surplus / |нетто|), недостач - остаток, так что pairSurplus - pairShortage == amountSum точно.
// Обе суммы неотрицательны. ok = false при переполнении int64.
func InventCorrectionPairSums(amountSum, surplus, shortage Amount) (pairSurplus, pairShortage Amount, ok bool) {
	net := new(big.Int).Sub(big.NewInt(int64(surplus)), big.NewInt(int64(shortage)))
	if net.Sign() == 0 || (net.Sign() > 0) != (amountSum > 0) {
		return 0, 0, false
	}
	part := new(big.Int).Mul(new(big.Int).Abs(big.NewInt(int64(amountSum))), big.NewInt(int64(surplus)))
	part.Quo(part, new(big.Int).Abs(net))
	if !part.IsInt64() {
		return 0, 0, false
	}
	pairSurplus = Amount(part.Int64())
	rest := new(big.Int).Sub(part, big.NewInt(int64(amountSum)))
	if !rest.IsInt64() || rest.Sign() < 0 {
		return 0, 0, false
	}
	return pairSurplus, Amount(rest.Int64()), true
}

// inventCorrectionPostViolations проверяет корректировку перед разноской и строит план. Правила: есть действующие
// строки (количество или сумма не нулевые); место хранения from_location_id задано; парный счет излишков (from_account)
// обязателен, если есть строки-излишки, недостач (to_account) - если есть недостачи; заданные оба парных счета в одной
// валюте; у каждой действующей строки есть счет, количество и сумма не противоположных знаков; счета строк в одной
// валюте. Одна валюта строк и пары: amount_sum - сумма строк со знаком (введенное значение не учитывается), парный
// счет не равен счету строки своего направления. Разные валюты: amount_sum обязателен (не нуль) и по знаку равен
// нетто-сумме строк; при нулевом нетто с ненулевыми суммами курс вывести нельзя (error.batch_rate_sign), если все
// суммы нулевые - курс не нужен и amount_sum должен быть нулевым. План: PairCurrency - валюта пары, LinesCurrency -
// валюта строк, LinesSum - нетто-сумма строк (со знаком), PairField - поле парного счета, по которому определена
// валюта, LinesField - "lines".
func inventCorrectionPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	effective, hasSurplus, hasShortage := correctionDirections(j.Lines)
	if len(effective) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	if j.FromLocation.ID == 0 {
		vs = append(vs, InventLocationRequired(FieldInventFromLocation))
	}
	if j.ToLocation.ID != 0 && j.ToLocation.ID != j.FromLocation.ID {
		vs = append(vs, InventLocationMismatch(FieldInventToLocation))
	}
	from, to := j.FromAccount, j.ToAccount
	if hasSurplus && from.ID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventFromAccount))
	}
	if hasShortage && to.ID == 0 {
		vs = append(vs, InventPairAccountRequired(FieldInventToAccount))
	}
	vs = append(vs, InventCorrectionAccountViolations(from, to)...)
	pairField, pair := j.correctionPair(hasSurplus, hasShortage)
	plan := InventPostPlan{PairCurrency: pair.Currency.ID, AmountSum: j.AmountSum, PairField: pairField,
		LinesField: FieldInventLines, HasSurplus: hasSurplus, HasShortage: hasShortage}

	surplus, shortage, currencies, lineVs := correctionLineSums(j.Lines, effective)
	vs = append(vs, lineVs...)
	plan.LinesSum = surplus - shortage // оба слагаемых неотрицательные: разность не переполняется
	switch {
	case len(currencies) > 1:
		return plan, append(vs, InventLinesCurrencyMixed(currencies))
	case len(currencies) == 0 || pair.ID == 0 || len(vs) > 0:
		return plan, vs
	}
	plan.LinesCurrency = currencies[0]
	if plan.PairCurrency == plan.LinesCurrency {
		plan.SameCurrency, plan.AmountSum = true, plan.LinesSum
		plan.PairSurplus, plan.PairShortage = surplus, shortage
		return plan, append(vs, correctionAccountsSame(j, effective)...)
	}
	return plan, append(vs, correctionRateViolations(&plan, surplus, shortage)...)
}

// correctionLineSums проверяет действующие строки корректировки (счет выбран, знаки количества и суммы не
// противоположны), суммирует суммы излишков и недостач (по модулю) и собирает валюты счетов строк по возрастанию.
func correctionLineSums(lines []InventLine, effective []int) (surplus, shortage Amount, currencies []CurrencyID, vs []Violation) {
	for _, i := range effective {
		l := lines[i]
		if l.Account.ID == 0 {
			vs = append(vs, InventLineAccountRequired(i))
		} else if !slices.Contains(currencies, l.Account.Currency.ID) {
			currencies = append(currencies, l.Account.Currency.ID)
		}
		if oppositeSigns(l.Qty, l.Amount) {
			vs = append(vs, InventLineSignMismatch(i))
			continue
		}
		var err error
		switch {
		case l.Amount > 0:
			surplus, err = AddAmounts(surplus, l.Amount)
		case l.Amount < 0:
			var abs Amount
			if abs, err = NegateAmount(l.Amount); err == nil {
				shortage, err = AddAmounts(shortage, abs)
			}
		}
		if err != nil {
			vs = append(vs, InventAmountInvalid(LineAmountField(i), l.Amount))
		}
	}
	slices.Sort(currencies)
	return surplus, shortage, currencies, vs
}

// correctionAccountsSame находит действующие строки, счет которых равен парному счету своего направления (при одной
// валюте такая проводка ничего не меняет).
func correctionAccountsSame(j InventJournal, effective []int) []Violation {
	var vs []Violation
	for _, i := range effective {
		l := j.Lines[i]
		if (correctionSurplus(l) && l.Account.ID == j.FromAccount.ID) || (correctionShortage(l) && l.Account.ID == j.ToAccount.ID) {
			vs = append(vs, InventAccountsSame(i, l.Account.ID))
		}
	}
	return vs
}

// correctionRateViolations проверяет amount_sum корректировки с разными валютами пары и строк и заполняет в плане
// суммы парных проводок (см. InventCorrectionPairSums).
func correctionRateViolations(plan *InventPostPlan, surplus, shortage Amount) []Violation {
	net, amountSum := plan.LinesSum, plan.AmountSum
	switch {
	case net == 0 && surplus == 0:
		// Все суммы нулевые: курс не нужен, парные проводки нулевые.
		if amountSum != 0 {
			return []Violation{InventAmountSumSign()}
		}
		return nil
	case net == 0:
		// Излишки и недостачи взаимно гасятся: курс вывести нельзя.
		cur := []CurrencyID{plan.PairCurrency, plan.LinesCurrency}
		slices.Sort(cur)
		return []Violation{BatchRateSign(cur[0], cur[1])}
	case amountSum == 0:
		return []Violation{InventAmountSumRequired()}
	case (net > 0) != (amountSum > 0):
		return []Violation{InventAmountSumSign()}
	}
	var ok bool
	if plan.PairSurplus, plan.PairShortage, ok = InventCorrectionPairSums(amountSum, surplus, shortage); !ok {
		return []Violation{InventAmountInvalid(FieldInventAmountSum, amountSum)}
	}
	return nil
}

// inventCorrectionLines строит проводки корректировки: на каждую действующую строку - ее счет на amount с
// номенклатурой, местом хранения и количеством (излишек - дебет, недостача - кредит; значения со знаком как
// сохранены); затем парная проводка излишков (кредит from_account на -PairSurplus) и недостач (дебет to_account на
// +PairShortage), каждая - только если есть строки своего направления, с контрагентом журнала; при разных валютах -
// дебет торгового счета валюты пары на amount_sum и кредит торгового счета валюты строк на нетто-сумму строк.
// Номера проводок: 0..m-1 - действующие строки (m - их число), затем парная проводка излишков (если есть), парная
// проводка недостач (если есть), торговые проводки (пара, затем строки).
func inventCorrectionLines(j InventJournal, p InventPostPlan, pairTrading, linesTrading AccountID) []BatchLineInput {
	effective, _, _ := correctionDirections(j.Lines)
	lines := make([]BatchLineInput, 0, len(effective)+4)
	loc := j.FromLocation.ID
	for _, i := range effective {
		l := j.Lines[i]
		lines = append(lines, BatchLineInput{AccountID: l.Account.ID, Amount: l.Amount, ItemID: l.Item.ID, LocationID: loc, Qty: l.Qty})
	}
	if p.HasSurplus {
		lines = append(lines, BatchLineInput{AccountID: j.FromAccount.ID, Amount: -p.PairSurplus, CounterpartyID: j.Counterparty.ID})
	}
	if p.HasShortage {
		lines = append(lines, BatchLineInput{AccountID: j.ToAccount.ID, Amount: p.PairShortage, CounterpartyID: j.Counterparty.ID})
	}
	if !p.SameCurrency {
		lines = append(lines, BatchLineInput{AccountID: pairTrading, Amount: p.AmountSum},
			BatchLineInput{AccountID: linesTrading, Amount: -p.LinesSum})
	}
	return lines
}

// inventCorrectionFieldOf возвращает поле корректировки для нарушения проводки с номером k и путем-суффиксом suffix
// (нумерацию см. inventCorrectionLines): проводка строки - ее номенклатура, количество, место хранения (from_location_id)
// или счет; парная проводка - контрагент журнала (при нарушении контрагента) либо парный счет своего направления;
// торговые проводки - парный счет, по которому определена валюта пары, и строки ("lines").
func inventCorrectionFieldOf(k int, suffix string, j InventJournal) string {
	effective, hasSurplus, hasShortage := correctionDirections(j.Lines)
	m := len(effective)
	if k < 0 {
		return ""
	}
	if k < m {
		i := effective[k]
		switch suffix {
		case suffixItem:
			return LineItemField(i)
		case suffixQty:
			return LineQtyField(i)
		case suffixLocation:
			return FieldInventFromLocation
		}
		return LineAccountField(i)
	}
	var pairs []string // поля парных проводок по порядку номеров
	if hasSurplus {
		pairs = append(pairs, FieldInventFromAccount)
	}
	if hasShortage {
		pairs = append(pairs, FieldInventToAccount)
	}
	switch k -= m; {
	case k < len(pairs):
		if suffix == suffixCounterparty {
			return FieldInventCounterparty
		}
		return pairs[k]
	case k == len(pairs):
		field, _ := j.correctionPair(hasSurplus, hasShortage)
		return field
	case k == len(pairs)+1:
		return FieldInventLines
	}
	return ""
}
