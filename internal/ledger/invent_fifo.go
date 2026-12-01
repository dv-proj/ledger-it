package ledger

// Партии FIFO в разноске складского журнала. Расходные строки FIFO-номенклатуры (списание, недостача корректировки,
// перемещение) получают части по партиям и расчетную сумму (введенная пользователем не используется), переоценка
// корректировки (qty = 0) раскладывается по партиям; проводки таких строк дробятся по частям (splitInventLots).
// Приходные строки (поступление, излишек) партию получают при проведении.

// InventLotUse - как строка журнала берет партии FIFO.
type InventLotUse int

const (
	// InventLotNone - без партий при разноске: номенклатура со средней или приход (партию создает проведение).
	InventLotNone InventLotUse = iota
	// InventLotExpense - расход по партиям: строка списания или недостачи корректировки (qty < 0).
	InventLotExpense
	// InventLotRevaluation - переоценка партий: строка корректировки с qty = 0 и ненулевой суммой.
	InventLotRevaluation
	// InventLotTransfer - перенос партий на склад-получатель: строка перемещения.
	InventLotTransfer
)

// computed сообщает, что сумму строки вычисляет разноска по партиям (расход и перемещение).
func (u InventLotUse) computed() bool { return u == InventLotExpense || u == InventLotTransfer }

// InventLotUses возвращает, как строки журнала j берут партии FIFO (номер как в Lines); fifo - номенклатура с
// действующим способом FIFO. Строки с недопустимым количеством партий не берут (их отклоняет InventPostViolations).
// nil - партий не берет ни одна строка.
func InventLotUses(j InventJournal, fifo map[ItemID]bool) []InventLotUse {
	var res []InventLotUse
	op := j.Operation.ID
	for i, l := range j.Lines {
		if !fifo[l.Item.ID] || l.Item.Type.ID != ItemTypeItem {
			continue
		}
		u := InventLotNone
		switch {
		case op.isWriteoff() && l.Qty > 0:
			u = InventLotExpense
		case op.isTransfer() && l.Qty > 0:
			u = InventLotTransfer
		case op.isCorrection() && l.Qty < 0:
			u = InventLotExpense
		case op.isCorrection() && l.Qty == 0 && l.Amount != 0:
			u = InventLotRevaluation
		}
		if u == InventLotNone {
			continue
		}
		if res == nil {
			res = make([]InventLotUse, len(j.Lines))
		}
		res[i] = u
	}
	return res
}

// ClearInventLotAmounts обнуляет суммы строк журнала j, которые вычисляет разноска по партиям (uses - InventLotUses):
// введенное значение не учитывается и не дает нарушений.
func ClearInventLotAmounts(j *InventJournal, uses []InventLotUse) {
	for i, u := range uses {
		if u.computed() {
			j.Lines[i].Amount = 0
		}
	}
}

// SetInventLineLots записывает в строку i журнала j части по партиям parts и, у расхода и перемещения, расчетную
// сумму строки - сумму частей (у недостачи корректировки - со знаком минус, как хранится строка).
func SetInventLineLots(j *InventJournal, i int, u InventLotUse, parts []LotPart) {
	l := &j.Lines[i]
	l.Lots = parts
	if !u.computed() {
		return
	}
	l.Amount = LotPartsAmount(parts)
	if j.Operation.ID.isCorrection() {
		l.Amount = -l.Amount
	}
}

// splitInventLots дробит проводки строк журнала с частями по партиям (InventLine.Lots) по частям: проводка счета
// склада - на строки частей (ledger.LotLines: у расхода количество и сумма со знаком минус), парная проводка - на
// доли своей суммы пропорционально модулям сумм частей (при парном счете в валюте склада - ровно суммы частей). Набор
// аналитик, поле и строка журнала у частей те же, что у исходной проводки; торговые проводки и проводки строк без
// партий не меняются, итоги проводок по валютам тоже.
func splitInventLots(entries []InventEntry, lines []InventLine) []InventEntry {
	res := make([]InventEntry, 0, len(entries))
	for _, e := range entries {
		if e.trading || e.Line < 0 || e.Line >= len(lines) || len(lines[e.Line].Lots) == 0 {
			res = append(res, e)
			continue
		}
		parts := lines[e.Line].Lots
		if !e.Pair {
			for _, l := range LotLines(e.BatchLineInput, parts, e.Qty < 0) {
				part := e
				part.BatchLineInput = l
				res = append(res, part)
			}
			continue
		}
		weights := make([]Amount, len(parts))
		for k, p := range parts {
			weights[k] = p.Amount
			if p.Amount < 0 {
				weights[k] = -p.Amount
			}
		}
		shares, err := AllocateAmount(e.Amount, weights)
		if err != nil {
			// Веса неотрицательные: доли не больше суммы проводки по модулю, переполнения не бывает.
			res = append(res, e)
			continue
		}
		for _, s := range shares {
			part := e
			part.Amount = s
			res = append(res, part)
		}
	}
	return res
}
