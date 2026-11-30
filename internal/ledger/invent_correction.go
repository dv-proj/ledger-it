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
// строки (количество или сумма не нулевые); склад from_location_id задан и у него есть счет; парный счет излишков
// (from_account) обязателен, если есть строки-излишки, недостач (to_account) - если есть недостачи; заданные оба
// парных счета в одной валюте; количество и сумма строк не противоположных знаков; парный счет не равен счету склада.
// Валюта пары равна валюте журнала: amount_sum - сумма строк со знаком (введенное значение не учитывается). Валюта
// пары - вторая валюта: amount_sum обязателен (не нуль) и по знаку равен нетто-сумме строк; при нулевом нетто с
// ненулевыми суммами курс вывести нельзя (error.batch_rate_sign), если все суммы нулевые - курс не нужен и amount_sum
// должен быть нулевым.
func inventCorrectionPostViolations(j InventJournal) (InventPostPlan, []Violation) {
	var vs []Violation
	effective, hasSurplus, hasShortage := correctionDirections(j.Lines)
	if len(effective) == 0 {
		vs = append(vs, InventLinesRequired())
	}
	vs = append(vs, stockAccountViolations(FieldInventFromLocation, j.FromLocation, j.FromStock)...)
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
	surplus, shortage, lineVs := correctionLineSums(j.Lines, effective)
	vs = append(vs, lineVs...)
	plan := newInventPlan(j, surplus-shortage) // оба слагаемых неотрицательные: разность не переполняется
	plan.HasSurplus, plan.HasShortage = hasSurplus, hasShortage
	pair := j.PairAccount()
	if j.FromStock.ID == 0 || pair.ID == 0 || len(vs) > 0 {
		return plan, vs
	}
	for _, a := range []struct {
		field string
		acc   InventAccount
		used  bool
	}{{FieldInventFromAccount, from, hasSurplus}, {FieldInventToAccount, to, hasShortage}} {
		if a.used && a.acc.ID == j.FromStock.ID {
			vs = append(vs, InventAccountsSame(a.field, a.acc.ID))
		}
	}
	plan.Trading = pair.Currency.ID != j.FromStock.Currency.ID
	if plan.Second == "" {
		plan.PairSurplus, plan.PairShortage = surplus, shortage
	} else {
		plan.AmountSum = j.AmountSum
		if rateVs := correctionRateViolations(&plan, surplus, shortage); len(rateVs) > 0 {
			return plan, append(vs, rateVs...)
		}
	}
	var err error
	if plan.PairShares, err = correctionPairShares(j.Lines, effective, plan.PairSurplus, plan.PairShortage); err != nil {
		vs = append(vs, InventAmountInvalid(FieldInventAmountSum, plan.AmountSum))
	}
	return plan, vs
}

// correctionPairShares распределяет итоги парных проводок корректировки по ее действующим строкам effective:
// pairSurplus - по строкам-излишкам, pairShortage - по строкам-недостачам, пропорционально модулям сумм строк
// (AllocateAmount: остаток округления - строке с наибольшим весом). Если итог равен сумме модулей строк своего
// направления (парный счет в валюте журнала), каждая строка получает модуль своей суммы. Строки с нулевой суммой
// получают 0; если нулевые суммы у всех строк направления, итог направления тоже нулевой (см.
// inventCorrectionPostViolations). Возвращает суммы по номерам lines (у недействующих строк 0), неотрицательные.
func correctionPairShares(lines []InventLine, effective []int, pairSurplus, pairShortage Amount) ([]Amount, error) {
	res := make([]Amount, len(lines))
	for _, dir := range []struct {
		surplus bool
		total   Amount
	}{{true, pairSurplus}, {false, pairShortage}} {
		var idx []int
		var weights []Amount
		for _, i := range effective {
			if correctionSurplus(lines[i]) != dir.surplus {
				continue
			}
			w := lines[i].Amount
			if w < 0 {
				w = -w // MinInt64 отсеян проверкой сумм строк
			}
			idx, weights = append(idx, i), append(weights, w)
		}
		shares, err := AllocateAmount(dir.total, weights)
		if err != nil {
			return nil, err
		}
		for k, i := range idx {
			res[i] = shares[k]
		}
	}
	return res, nil
}

// correctionLineSums проверяет действующие строки корректировки (знаки количества и суммы не противоположны) и
// суммирует суммы излишков и недостач (по модулю).
func correctionLineSums(lines []InventLine, effective []int) (surplus, shortage Amount, vs []Violation) {
	for _, i := range effective {
		l := lines[i]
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
	return surplus, shortage, vs
}

// correctionRateViolations проверяет amount_sum корректировки со второй валютой (валюта пары) и заполняет в плане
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
		cur := []CurrencyID{plan.Second, plan.Currency}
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

// inventCorrectionEntries строит проводки корректировки: на каждую действующую строку - счет склада на amount с
// номенклатурой, складом и количеством (излишек - дебет, недостача - кредит; значения со знаком как сохранены); затем
// на каждую действующую строку по порядку ее парная проводка: у излишка кредит from_account на -PairShares[i], у
// недостачи дебет to_account на +PairShares[i] (в сумме - PairSurplus и PairShortage плана). Набор аналитик журнала
// ставит InventEntries.
func inventCorrectionEntries(j InventJournal, p InventPostPlan) []InventEntry {
	effective, _, _ := correctionDirections(j.Lines)
	entries := make([]InventEntry, 0, 2*len(effective)+2)
	stock, loc := j.FromStock, j.FromLocation.ID
	for _, i := range effective {
		l := j.Lines[i]
		entries = append(entries, InventEntry{BatchLineInput: BatchLineInput{AccountID: stock.ID, Amount: l.Amount,
			ItemID: l.Item.ID, LocationID: loc, Qty: l.Qty}, Currency: stock.Currency.ID, Field: FieldInventFromLocation, Line: i})
	}
	for _, i := range effective {
		var share Amount
		if i < len(p.PairShares) {
			share = p.PairShares[i]
		}
		e := InventEntry{BatchLineInput: BatchLineInput{AccountID: j.ToAccount.ID, Amount: share},
			Currency: j.ToAccount.Currency.ID, Field: FieldInventToAccount, Line: i, Pair: true}
		if correctionSurplus(j.Lines[i]) {
			e.AccountID, e.Amount, e.Currency, e.Field = j.FromAccount.ID, -share, j.FromAccount.Currency.ID, FieldInventFromAccount
		}
		entries = append(entries, e)
	}
	return entries
}
