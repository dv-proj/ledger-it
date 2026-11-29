package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrContractNotVendor - договор не вида «С поставщиком».
var ErrContractNotVendor = errors.New("contract is not a vendor contract")

// vendorItemCols и vendorItemJoins - столбцы номенклатуры строки договора с поставщиком (таблица t, столбец item_id) и
// их соединения; порядок столбцов - как в scanVendorLine.
const (
	vendorItemCols = `t.id, t.qty, t.amount, t.expensed, itm.id, itm.sku, itm.name, g.full_code, ity.id, ity.label,
	un.id, un.code, un.name, un.denom`
	vendorItemJoins = ` JOIN item itm ON itm.id = t.item_id
	JOIN item_group g ON g.id = itm.item_group_id
	JOIN item_type ity ON ity.id = itm.item_type_id
	JOIN unit un ON un.id = itm.unit_id`
)

// vendorLineDest возвращает адреса для Scan столбцов vendorItemCols в строку l; номенклатуру строит ref.lineItem.
func vendorLineDest(l *ledger.ContractVendorLine, ref *stockRefColumns) []any {
	return []any{&l.ID, &l.Qty, &l.Amount, &l.Expensed, &ref.item, &ref.sku, &ref.itemName, &ref.group, &ref.typeID,
		&ref.typeLabel, &ref.unit, &ref.unitCode, &ref.unitName, &ref.unitDenom}
}

// loadVendorLines читает строки договора с поставщиком из таблицы table (ключ - столбец key, side - выражение стороны
// строки изменения условий или ”) по условию cond над ней (таблица t) по порядку line_no и передает каждую в add.
func loadVendorLines(ctx context.Context, q rowsQueryer, table, key, side, cond string, args []any,
	add func(key int64, side string, l ledger.ContractVendorLine) error) error {
	return scanRows(ctx, q, `SELECT t.`+key+`, `+side+`, `+vendorItemCols+` FROM `+table+` t`+vendorItemJoins+`
		WHERE `+cond+` ORDER BY t.`+key+`, t.line_no`, args,
		func(scan func(...any) error) error {
			var (
				k   int64
				s   string
				l   ledger.ContractVendorLine
				ref stockRefColumns
			)
			if err := scan(append([]any{&k, &s}, vendorLineDest(&l, &ref)...)...); err != nil {
				return err
			}
			l.Item = ref.lineItem()
			return add(k, s, l)
		})
}

// loadContractVendors читает реквизиты договоров с поставщиком contracts (индекс по id - index), выбранных условием
// where, в их поля Vendor вместе с шаблоном поставки.
func loadContractVendors(ctx context.Context, q rowsQueryer, contracts []ledger.Contract, index map[ledger.ContractID]int,
	where string, args []any) error {
	in := ` IN (SELECT d.id FROM contract_table d WHERE ` + where + `)`
	err := scanRows(ctx, q, `SELECT v.contract_id, `+accountColsOf("ba")+`, `+accountColsOf("ea")+`, loc.id, loc.code, loc.name
		FROM contract_vendor v`+accountJoinOf("ba", "v.balance_account_id")+accountJoinOf("ea", "v.expense_account_id")+`
		LEFT JOIN location loc ON loc.id = v.location_id
		WHERE v.contract_id`+in, args,
		func(scan func(...any) error) error {
			var (
				id     ledger.ContractID
				ba, ea inventAccountColumns
				loc    nullLocationRef
			)
			dst := append(append(append([]any{&id}, ba.dest()...), ea.dest()...), loc.dest()...)
			if err := scan(dst...); err != nil {
				return err
			}
			i, ok := index[id]
			if !ok {
				return fmt.Errorf("contract vendor refers to unexpected contract %d", id)
			}
			contracts[i].Vendor = &ledger.ContractVendor{BalanceAccount: ba.value(), ExpenseAccount: ea.value(), Location: loc.ref()}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list contract vendors: %w", err)
	}
	err = loadVendorLines(ctx, q, "contract_vendor_template", "contract_id", "''", "t.contract_id"+in, args,
		func(key int64, _ string, l ledger.ContractVendorLine) error {
			i, ok := index[ledger.ContractID(key)]
			if !ok || contracts[i].Vendor == nil {
				return fmt.Errorf("vendor template line %d refers to unexpected contract %d", l.ID, key)
			}
			contracts[i].Vendor.Template = append(contracts[i].Vendor.Template, l)
			return nil
		})
	if err != nil {
		return fmt.Errorf("list vendor templates: %w", err)
	}
	return nil
}

// loadVendorDeliveries читает склад и строки поставок среди операций batches (индекс по id - index), выбранных условием
// where.
func loadVendorDeliveries(ctx context.Context, q rowsQueryer, batches []ledger.ContractBatch,
	index map[ledger.ContractBatchID]int, where string, args []any) error {
	in := ` IN (SELECT b.id FROM contract_batch b WHERE ` + where + `)`
	err := scanRows(ctx, q, `SELECT x.batch_id, loc.id, loc.code, loc.name FROM contract_vendor_delivery x
		LEFT JOIN location loc ON loc.id = x.location_id WHERE x.batch_id`+in, args,
		func(scan func(...any) error) error {
			var (
				id  ledger.ContractBatchID
				loc nullLocationRef
			)
			if err := scan(append([]any{&id}, loc.dest()...)...); err != nil {
				return err
			}
			i, ok := index[id]
			if !ok {
				return fmt.Errorf("delivery values refer to unexpected operation %d", id)
			}
			batches[i].Location = loc.ref()
			return nil
		})
	if err != nil {
		return fmt.Errorf("list contract deliveries: %w", err)
	}
	err = loadVendorLines(ctx, q, "contract_vendor_line", "batch_id", "''", "t.batch_id"+in, args,
		func(key int64, _ string, l ledger.ContractVendorLine) error {
			i, ok := index[ledger.ContractBatchID(key)]
			if !ok {
				return fmt.Errorf("delivery line %d refers to unexpected operation %d", l.ID, key)
			}
			batches[i].VendorLines = append(batches[i].VendorLines, l)
			return nil
		})
	if err != nil {
		return fmt.Errorf("list delivery lines: %w", err)
	}
	return nil
}

// insertVendorLines вставляет строки lines по порядку запросом query (первые столбцы - ключ и номер строки, затем
// номенклатура, количество, сумма и признак «сразу в расход»).
func insertVendorLines(ctx context.Context, tx *sql.Tx, query string, key int64, lines []ledger.ContractVendorLineInput) error {
	for i, l := range lines {
		if _, err := tx.ExecContext(ctx, query, key, i, int64(l.ItemID), int64(l.Qty), int64(l.Amount), l.Expensed); err != nil {
			return fmt.Errorf("insert vendor line %d of %d: %w", i, key, err)
		}
	}
	return nil
}

// insertVendorTemplate вставляет шаблон поставки договора id.
func insertVendorTemplate(ctx context.Context, tx *sql.Tx, id ledger.ContractID, lines []ledger.ContractVendorLineInput) error {
	return insertVendorLines(ctx, tx, `INSERT INTO contract_vendor_template (contract_id, line_no, item_id, qty, amount, expensed)
	  VALUES (?, ?, ?, ?, ?, ?)`, int64(id), lines)
}

// vendorKindStore возвращает хранение вида «С поставщиком» (см. contractKindStore).
func vendorKindStore() contractKindStore {
	return contractKindStore{
		id:        ledger.ContractKindVendor,
		deleteSQL: `DELETE FROM contract_vendor WHERE contract_id = ?`,
		// Баланс - остаток счета баланса по всем проведенным проводкам главной книги (по контрагенту договора, если счет
		// ведется по контрагентам) со знаком проводки.
		balanceSQL: `+ ifnull((SELECT (SELECT sum(lt.amount) FROM ledger_trans lt
	                          JOIN ledger_batch lb ON lb.id = lt.ledger_batch_id AND lb.posted = 1
	                          WHERE lt.ledger_account_id = v.balance_account_id
	                            AND (` + effectiveCounterpartyRequired + ` = 0 OR lt.counterparty_id = d.counterparty_id))
	                FROM contract_vendor v JOIN ledger_accounts a ON a.id = v.balance_account_id
	                WHERE v.contract_id = d.id), 0)`,
		load: loadContractVendors,
		write: func(ctx context.Context, tx *sql.Tx, id ledger.ContractID, in ledger.ContractInput) error {
			if in.Vendor == nil {
				return nil
			}
			return writeContractVendor(ctx, tx, id, in.Currency, *in.Vendor)
		},
		inputViolations: func(ctx context.Context, q queryer, _ ledger.ContractID, in ledger.ContractInput) ([]ledger.Violation, error) {
			if in.Vendor == nil {
				return nil, nil
			}
			return vendorInputViolations(ctx, q, in.Currency, *in.Vendor)
		},
		remindDraft: vendorRemindDraft,
		termsAccounts: func(t ledger.ContractTermsInput) []termsAccount {
			if v := t.Vendor; v != nil {
				return []termsAccount{{v.ExpenseAccountID, ledger.FieldContractVendorExpenseAccount, ledger.ContractAccountUnknown}}
			}
			return nil
		},
		termsViolations: func(ctx context.Context, q dbReader, c ledger.Contract, t ledger.ContractTermsInput) ([]ledger.Violation, error) {
			if t.Vendor == nil || c.Vendor == nil {
				return nil, nil
			}
			return vendorTermsRefViolations(ctx, q, c.Currency.ID, c.Vendor.BalanceAccount.ID, *t.Vendor)
		},
		insertAmend: insertVendorAmendValues,
		setAmendOld: setVendorAmendOld,
		applyTerms:  applyVendorTerms,
		loadAmends:  loadVendorAmends,
	}
}

// vendorRemindDraft создает черновик-копию поставки или платежа (возврата) sample договора с поставщиком c с моментом
// dateTime и примечанием note.
func vendorRemindDraft(ctx context.Context, tx *sql.Tx, c ledger.Contract, sample ledger.ContractBatch, dateTime int64,
	note string) (ledger.ContractBatch, []ledger.Violation, error) {
	if sample.Operation.ID != ledger.ContractOpDelivery {
		return saveVendorPaymentTx(ctx, tx, 0, ledger.ContractVendorPaymentInput{ContractID: c.ID,
			Operation: sample.Operation.ID, DateTime: dateTime, Note: note, AccountID: sample.Account.ID, Amount: sample.Amount})
	}
	in := ledger.ContractVendorDeliveryInput{ContractID: c.ID, DateTime: dateTime, Note: note, LocationID: sample.Location.ID,
		AccountID: sample.Account.ID, Amount: sample.Amount}
	for _, l := range sample.VendorLines {
		in.Lines = append(in.Lines, l.Input())
	}
	return saveVendorDeliveryTx(ctx, tx, 0, in)
}

// writeContractVendor вставляет реквизиты договора с поставщиком id в валюте currency вместе с шаблоном поставки.
func writeContractVendor(ctx context.Context, tx *sql.Tx, id ledger.ContractID, currency ledger.CurrencyID,
	v ledger.ContractVendorInput) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_vendor (contract_id, kind_id, currency_id, balance_account_id,
	  expense_account_id, location_id) VALUES (?, 'vendor', ?, ?, ?, ?)`, int64(id), string(currency), int64(v.BalanceAccountID),
		int64(v.ExpenseAccountID), nullableID(int64(v.LocationID))); err != nil {
		return fmt.Errorf("insert vendor terms of contract %d: %w", id, err)
	}
	return insertVendorTemplate(ctx, tx, id, v.Template)
}

// applyVendorTerms записывает условия договора с поставщиком из terms (если они есть) в договор id: счет издержек,
// склад и шаблон поставки.
func applyVendorTerms(ctx context.Context, tx *sql.Tx, id ledger.ContractID, terms ledger.ContractTerms) error {
	if terms.Vendor == nil {
		return nil
	}
	t := *terms.Vendor
	if _, err := tx.ExecContext(ctx, `UPDATE contract_vendor SET expense_account_id = ?, location_id = ? WHERE contract_id = ?`,
		int64(t.ExpenseAccount.ID), nullableID(int64(t.Location.ID)), int64(id)); err != nil {
		return fmt.Errorf("set vendor terms of contract %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_vendor_template WHERE contract_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete vendor template of contract %d: %w", id, err)
	}
	var lines []ledger.ContractVendorLineInput
	for _, l := range t.Template {
		lines = append(lines, l.Input())
	}
	return insertVendorTemplate(ctx, tx, id, lines)
}

// accountKindOf читает вид счета id.
func accountKindOf(ctx context.Context, q queryer, id ledger.AccountID) (ledger.KindID, error) {
	var kind string
	if err := q.QueryRowContext(ctx, `SELECT account_kind_id FROM ledger_accounts WHERE id = ?`, int64(id)).Scan(&kind); err != nil {
		return "", fmt.Errorf("read kind of account %d: %w", id, err)
	}
	return ledger.KindID(kind), nil
}

// vendorInputViolations проверяет по БД реквизиты договора с поставщиком v в валюте currency: счета баланса и издержек
// существуют, не виртуальные и не торговые, в валюте договора; счет баланса - из разделов «Активы» или «Обязательства»,
// счет издержек - из раздела «Издержки» (иначе предупреждения); склад и строки шаблона - vendorTermsRefViolations.
func vendorInputViolations(ctx context.Context, q queryer, currency ledger.CurrencyID,
	v ledger.ContractVendorInput) ([]ledger.Violation, error) {
	accs, vs, err := checkedTermsAccounts(ctx, q, currency, []termsAccount{
		{v.BalanceAccountID, ledger.FieldContractVendorBalanceAccount, ledger.ContractAccountUnknown},
		{v.ExpenseAccountID, ledger.FieldContractVendorExpenseAccount, ledger.ContractAccountUnknown}})
	if err != nil {
		return nil, err
	}
	if id := accs[0].ID; id != 0 {
		kind, kerr := accountKindOf(ctx, q, id)
		if kerr != nil {
			return nil, kerr
		}
		if kind != ledger.KindAssets && kind != ledger.KindLiabilities {
			vs = append(vs, ledger.ContractVendorBalanceAccountKindInvalid(id))
		}
	}
	if id := accs[1].ID; id != 0 {
		kind, kerr := accountKindOf(ctx, q, id)
		if kerr != nil {
			return nil, kerr
		}
		if kind != ledger.KindExpenses {
			vs = append(vs, ledger.ContractVendorExpenseAccountKindInvalid(id))
		}
	}
	refVs, err := vendorTermsRefViolations(ctx, q, currency, v.BalanceAccountID,
		ledger.ContractVendorTermsInput{ExpenseAccountID: v.ExpenseAccountID, LocationID: v.LocationID, Template: v.Template})
	return append(vs, refVs...), err
}

// vendorTermsRefViolations проверяет по БД условия договора с поставщиком t (валюта currency, счет баланса balance):
// счет издержек не совпадает со счетом баланса, склад существует и его счет в валюте договора, номенклатура строк
// шаблона существует, у услуги нет признака «сразу в расход». Счет издержек проверяет вызывающий.
func vendorTermsRefViolations(ctx context.Context, q queryer, currency ledger.CurrencyID, balance ledger.AccountID,
	t ledger.ContractVendorTermsInput) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	if balance != 0 && t.ExpenseAccountID == balance {
		vs = append(vs, ledger.ContractAccountSameAsVendorBalance(ledger.FieldContractVendorExpenseAccount, balance))
	}
	locVs, err := vendorLocationViolations(ctx, q, ledger.FieldContractVendorLocation, t.LocationID, currency, false)
	if err != nil {
		return nil, err
	}
	_, itemVs, err := vendorItemViolations(ctx, q, ledger.FieldContractVendorTemplate, t.Template, false)
	if err != nil {
		return nil, err
	}
	return append(append(vs, locVs...), itemVs...), nil
}

// vendorLocationViolations читает склад id (0 - не выбран) и проверяет его для поля field
// (ledger.VendorLocationViolations): склад существует, выбран, если нужен (required), у него есть счет в валюте договора
// currency.
func vendorLocationViolations(ctx context.Context, q queryer, field string, id ledger.LocationID, currency ledger.CurrencyID,
	required bool) ([]ledger.Violation, error) {
	if id == 0 {
		return ledger.VendorLocationViolations(field, ledger.LocationRef{}, ledger.InventAccount{}, currency, required), nil
	}
	acc, code, err := locationAccount(ctx, q, id)
	switch {
	case errors.Is(err, ErrLocationNotFound):
		return []ledger.Violation{ledger.ContractVendorLocationUnknown(field, id)}, nil
	case err != nil:
		return nil, err
	}
	return ledger.VendorLocationViolations(field, ledger.LocationRef{ID: id, Code: code}, acc, currency, required), nil
}

// vendorItemViolations проверяет по БД номенклатуру строк lines списка prefix: она существует, у услуги нет признака
// «сразу в расход»; при qtyRequired у товара с суммой должно быть количество. Возвращает и признак "есть товар".
func vendorItemViolations(ctx context.Context, q queryer, prefix string, lines []ledger.ContractVendorLineInput,
	qtyRequired bool) (goods bool, vs []ledger.Violation, err error) {
	for i, l := range lines {
		if l.ItemID == 0 {
			continue
		}
		it, found, rerr := readPurchItem(ctx, q, l.ItemID)
		switch {
		case rerr != nil:
			return false, nil, rerr
		case !found:
			vs = append(vs, ledger.ContractVendorLineItemUnknown(ledger.VendorLineField(prefix, i, "item_id"), l.ItemID))
			continue
		case it.service():
			if l.Expensed {
				vs = append(vs, ledger.ContractVendorLineExpensedService(ledger.VendorLineField(prefix, i, "expensed"), l.ItemID))
			}
			continue
		}
		goods = true
		if qtyRequired && l.Qty == 0 && l.Amount > 0 {
			// Сумма остатка без количества недопустима.
			vs = append(vs, ledger.PurchQtyRequired(i))
		}
	}
	return goods, vs, nil
}

// vendorOperationContract возвращает договор сохраняемой операции op договора с поставщиком: у новой (id == 0) -
// договор contractID, у существующей - ее договор и операцию. Существующая операция не того вида (is) или проведена -
// нарушение; вид договора не допускает операцию - тоже.
func vendorOperationContract(ctx context.Context, q dbReader, id ledger.ContractBatchID, contractID ledger.ContractID,
	op ledger.ContractOperationID, is func(ledger.ContractOperationID) bool) (ledger.Contract, ledger.ContractOperationID,
	[]ledger.Violation, error) {
	if id == 0 && !is(op) {
		return ledger.Contract{}, "", []ledger.Violation{ledger.ContractNotVendorOperation(ledger.FieldContractOperation, op)}, nil
	}
	c, op, vs, err := contractOperationTarget(ctx, q, id, contractID, op, func(cur ledger.ContractBatch) (ledger.Violation, bool) {
		return ledger.ContractNotVendorOperation(ledger.FieldContractID, cur.Operation.ID),
			cur.Kind != ledger.ContractKindVendor || !is(cur.Operation.ID)
	})
	if err != nil || len(vs) > 0 {
		return ledger.Contract{}, "", vs, err
	}
	if !c.Kind.ID.AllowsOperation(op) || c.Vendor == nil {
		return ledger.Contract{}, "", []ledger.Violation{ledger.ContractOperationUnsupported(c.Kind.ID, op)}, nil
	}
	return c, op, nil, nil
}

// CreateVendorDelivery добавляет непроведенную поставку по открытому договору с поставщиком в одной транзакции: шапка
// (счет оплаты - contract_batch.account_id), склад получения, строки ТМЦ и при сумме оплаты больше нуля строки оплаты Дт
// счет баланса / Кт счет оплаты с контрагентом договора. Нарушения: момент и его границы, сумма оплаты
// (error.contract_vendor_amount_invalid), счет оплаты не выбран при оплате (error.contract_account_required), не найден,
// виртуальный или торговый, в другой валюте или совпадает со счетом баланса (error.contract_vendor_account_same_as_balance),
// строки (error.contract_vendor_line_*, error.contract_vendor_lines_required, error.purch_qty_required - у товара с
// суммой нет количества), склад (error.contract_vendor_location_required при товаре, error.contract_vendor_location_unknown,
// error.location_account_required, error.contract_vendor_location_currency), вид договора не допускает операцию,
// договор не открыт. При нарушениях ничего не сохраняется; неизвестный договор - ErrContractNotFound.
func (s *Service) CreateVendorDelivery(ctx context.Context,
	in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractOperation(ctx, "contract delivery", func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveVendorDeliveryTx(ctx, tx, 0, in)
	})
}

// UpdateVendorDelivery изменяет непроведенную поставку (правила - как при создании; in.ContractID игнорируется, строки
// заменяют прежние целиком). Проведенная - error.contract_posted; операция не поставка - error.contract_not_vendor_operation;
// неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateVendorDelivery(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.updateContractOperation(ctx, "contract delivery", id, func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveVendorDeliveryTx(ctx, tx, id, in)
	})
}

// CreateVendorPayment добавляет непроведенный платеж поставщику (in.Operation = payment: Дт счет баланса / Кт счет
// in.AccountID) или возврат средств от него (refund: Дт счет in.AccountID / Кт счет баланса) по открытому договору с
// поставщиком в одной транзакции; контрагент строк - контрагент договора. Нарушения: операция не платеж и не возврат
// (error.contract_not_vendor_operation), момент и его границы, сумма (error.contract_amount_invalid), счет не выбран
// (error.contract_account_required), не найден, виртуальный или торговый, в другой валюте или совпадает со счетом
// баланса, вид договора не допускает операцию, договор не открыт. Неизвестный договор - ErrContractNotFound.
func (s *Service) CreateVendorPayment(ctx context.Context,
	in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.saveContractOperation(ctx, "contract vendor payment", func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveVendorPaymentTx(ctx, tx, 0, in)
	})
}

// UpdateVendorPayment изменяет непроведенный платеж или возврат (правила - как при создании; in.ContractID и
// in.Operation игнорируются). Проведенный - error.contract_posted; операция не платеж и не возврат договора с
// поставщиком - error.contract_not_vendor_operation; неизвестный id - ErrContractBatchNotFound.
func (s *Service) UpdateVendorPayment(ctx context.Context, id ledger.ContractBatchID,
	in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	return s.updateContractOperation(ctx, "contract vendor payment", id, func(tx *sql.Tx) (ledger.ContractBatch, []ledger.Violation, error) {
		return saveVendorPaymentTx(ctx, tx, id, in)
	})
}

// saveVendorDeliveryTx создает (id == 0) или изменяет поставку в транзакции tx и читает результат (см.
// CreateVendorDelivery); транзакцию фиксирует вызывающий. При нарушениях ничего не записано.
func saveVendorDeliveryTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractVendorDeliveryInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, op, vs, err := vendorOperationContract(ctx, tx, id, in.ContractID, ledger.ContractOpDelivery,
		func(o ledger.ContractOperationID) bool { return o == ledger.ContractOpDelivery })
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	in.DateTime = orNow(in.DateTime)
	vs = ledger.ContractOperationSaveViolations(contract, id == 0, op, in.DateTime, userLocation,
		ledger.ContractVendorDeliveryInputViolations(in)...)
	goods, itemVs, err := vendorItemViolations(ctx, tx, ledger.FieldContractLines, in.Lines, true)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	locVs, err := vendorLocationViolations(ctx, tx, ledger.FieldContractLocation, in.LocationID, contract.Currency.ID, goods)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	acc, accVs, err := contractOperationAccount(ctx, tx, in.AccountID, contract, false)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(append(append(vs, itemVs...), locVs...), accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, ledger.UniqueViolations(vs), nil
	}
	if id, err = writeContractBatchHeader(ctx, tx, id, contract, op, in.DateTime, in.Note, acc.ID); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if err = writeVendorDelivery(ctx, tx, id, in); err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if in.Amount > 0 {
		lines := ledger.ContractVendorPaymentLines(*contract.Vendor, ledger.ContractOpPayment, acc.ID, in.Amount)
		if err = insertAmountLines(ctx, tx, id, contract, lines); err != nil {
			return ledger.ContractBatch{}, nil, err
		}
	}
	saved, err := getContractBatch(ctx, tx, id)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	return saved, nil, nil
}

// writeVendorDelivery заново записывает склад и строки непроведенной поставки id.
func writeVendorDelivery(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, in ledger.ContractVendorDeliveryInput) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_vendor_delivery WHERE batch_id = ?`, int64(id)); err != nil {
		return fmt.Errorf("delete values of contract delivery %d: %w", id, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_vendor_delivery (batch_id, location_id) VALUES (?, ?)`, int64(id),
		nullableID(int64(in.LocationID))); err != nil {
		return fmt.Errorf("insert values of contract delivery %d: %w", id, err)
	}
	return insertVendorLines(ctx, tx, `INSERT INTO contract_vendor_line (batch_id, line_no, item_id, qty, amount, expensed)
	  VALUES (?, ?, ?, ?, ?, ?)`, int64(id), in.Lines)
}

// saveVendorPaymentTx создает (id == 0) или изменяет платеж или возврат договора с поставщиком в транзакции tx и
// читает результат (см. CreateVendorPayment); транзакцию фиксирует вызывающий. При нарушениях ничего не записано.
func saveVendorPaymentTx(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID,
	in ledger.ContractVendorPaymentInput) (ledger.ContractBatch, []ledger.Violation, error) {
	contract, op, vs, err := vendorOperationContract(ctx, tx, id, in.ContractID, in.Operation,
		ledger.ContractOperationID.IsVendorPayment)
	if err != nil || len(vs) > 0 {
		return ledger.ContractBatch{}, vs, err
	}
	in.DateTime = orNow(in.DateTime)
	vs = ledger.ContractOperationSaveViolations(contract, id == 0, op, in.DateTime, userLocation,
		ledger.ContractVendorPaymentInputViolations(in)...)
	acc, accVs, err := contractOperationAccount(ctx, tx, in.AccountID, contract, false)
	if err != nil {
		return ledger.ContractBatch{}, nil, err
	}
	if vs = append(vs, accVs...); len(vs) > 0 {
		return ledger.ContractBatch{}, vs, nil
	}
	return saveAmountOperation(ctx, tx, id, contract, op, in.DateTime, in.Note, acc.ID,
		ledger.ContractVendorPaymentLines(*contract.Vendor, op, acc.ID, in.Amount))
}

// GetVendorDefaults возвращает значения по умолчанию новых операций договора с поставщиком id: счет оплаты последней
// по дате (затем номеру) поставки с заданным счетом или платежа договора, проведенной или нет (пусто - таких нет), долг
// и аванс по балансу договора. Неизвестный договор - ErrContractNotFound, договор другого вида - ErrContractNotVendor.
func (s *Service) GetVendorDefaults(ctx context.Context, id ledger.ContractID) (ledger.VendorDefaults, error) {
	db := s.DB()
	if db == nil {
		return ledger.VendorDefaults{}, ErrNoDatabase
	}
	c, err := getContract(ctx, db, id)
	if err != nil {
		return ledger.VendorDefaults{}, err
	}
	if c.Vendor == nil {
		return ledger.VendorDefaults{}, fmt.Errorf("%w: id %d", ErrContractNotVendor, id)
	}
	last, err := defaultAccountOf(ctx, db, `SELECT account_id FROM contract_batch WHERE contract_id = ?
	  AND operation_id IN ('delivery', 'payment') AND account_id IS NOT NULL ORDER BY date_time DESC, id DESC LIMIT 1`, int64(id))
	if err != nil {
		return ledger.VendorDefaults{}, err
	}
	var acc ledger.InventAccount
	if last != 0 {
		if acc, _, _, err = inventAccount(ctx, db, last); err != nil {
			return ledger.VendorDefaults{}, err
		}
	}
	return ledger.VendorDefaultsOf(c, acc), nil
}

// postVendorDelivery разносит поставку cur договора с поставщиком contract в транзакции tx (см. PostContractBatch):
// проверяет ее полноту (ledger.ContractVendorDeliveryPostViolations, склад - по его текущему счету) и проводит операцию
// главной книги с проводками ledger.ContractVendorDeliveryLines: оплата, приход товара на склад (и списание товара
// «сразу в расход» на счет издержек), услуги на счет издержек. Возвращает нарушения.
func postVendorDelivery(ctx context.Context, tx *sql.Tx, cur ledger.ContractBatch, contract ledger.Contract) ([]ledger.Violation, error) {
	var location ledger.InventAccount
	if cur.Location.ID != 0 {
		var err error
		if location, _, err = locationAccount(ctx, tx, cur.Location.ID); err != nil {
			return nil, err
		}
	}
	if vs := ledger.ContractVendorDeliveryPostViolations(contract, cur, location); len(vs) > 0 {
		return vs, nil
	}
	return postContractLedger(ctx, tx, cur, contract, func(required map[ledger.AccountID]bool) []ledger.BatchLineInput {
		return ledger.ContractVendorDeliveryLines(contract, cur, location.ID, required)
	}, contract.Vendor.BalanceAccount.ID, contract.Vendor.ExpenseAccount.ID, location.ID)
}

// insertVendorAmendValues вставляет новые условия договора с поставщиком из t (если они есть) изменения условий id в
// валюте currency:
// счет издержек, склад и строки шаблона (side 'new').
func insertVendorAmendValues(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, currency ledger.CurrencyID,
	t ledger.ContractTermsInput) error {
	if t.Vendor == nil {
		return nil
	}
	v := *t.Vendor
	if _, err := tx.ExecContext(ctx, `INSERT INTO contract_vendor_amend (batch_id, kind_id, currency_id, new_expense_account_id,
	  new_location_id) VALUES (?, 'vendor', ?, ?, ?)`, int64(id), string(currency), int64(v.ExpenseAccountID),
		nullableID(int64(v.LocationID))); err != nil {
		return fmt.Errorf("insert vendor values of contract amendment %d: %w", id, err)
	}
	return insertVendorLines(ctx, tx, `INSERT INTO contract_vendor_amend_line (batch_id, side, line_no, item_id, qty, amount,
	  expensed) VALUES (?, 'new', ?, ?, ?, ?, ?)`, int64(id), v.Template)
}

// setVendorAmendOld записывает (old != nil) или очищает прежние условия договора с поставщиком изменения условий id:
// счет издержек, склад и строки шаблона (side 'old'). У изменения условий другого вида строк нет и ничего не меняется.
// Выполняется с признаком обхода ledger_auto_bypass до смены признака проведения.
func setVendorAmendOld(ctx context.Context, tx *sql.Tx, id ledger.ContractBatchID, old *ledger.ContractTerms) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM contract_vendor_amend_line WHERE batch_id = ? AND side = 'old'`, int64(id)); err != nil {
		return fmt.Errorf("delete previous vendor template of contract amendment %d: %w", id, err)
	}
	var expense, location any
	var lines []ledger.ContractVendorLineInput
	if old != nil && old.Vendor != nil {
		expense, location = int64(old.Vendor.ExpenseAccount.ID), nullableID(int64(old.Vendor.Location.ID))
		for _, l := range old.Vendor.Template {
			lines = append(lines, l.Input())
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE contract_vendor_amend SET old_expense_account_id = ?, old_location_id = ?
	  WHERE batch_id = ?`, expense, location, int64(id)); err != nil {
		return fmt.Errorf("set previous vendor values of contract amendment %d: %w", id, err)
	}
	return insertVendorLines(ctx, tx, `INSERT INTO contract_vendor_amend_line (batch_id, side, line_no, item_id, qty, amount,
	  expensed) VALUES (?, 'old', ?, ?, ?, ?, ?)`, int64(id), lines)
}

// loadVendorAmends читает значения изменений условий договора с поставщиком (условие in над contract_vendor_amend x) в
// значения операций, которые возвращает amend: новые и (у проведенных) прежние счет издержек, склад и шаблон.
func loadVendorAmends(ctx context.Context, q rowsQueryer, in string, args []any,
	amend func(ledger.ContractBatchID) (*ledger.ContractAmend, error)) error {
	err := scanRows(ctx, q, `SELECT x.batch_id, `+accountColsOf("ne")+`, `+accountColsOf("oe")+`, nl.id, nl.code, nl.name,
		ol.id, ol.code, ol.name FROM contract_vendor_amend x`+accountJoinOf("ne", "x.new_expense_account_id")+
		accountJoinOf("oe", "x.old_expense_account_id")+` LEFT JOIN location nl ON nl.id = x.new_location_id
		LEFT JOIN location ol ON ol.id = x.old_location_id`+in, args,
		func(scan func(...any) error) error {
			var (
				id     ledger.ContractBatchID
				ne, oe inventAccountColumns
				nl, ol nullLocationRef
			)
			dst := append(append(append(append([]any{&id}, ne.dest()...), oe.dest()...), nl.dest()...), ol.dest()...)
			if err := scan(dst...); err != nil {
				return err
			}
			a, err := amend(id)
			if err != nil {
				return err
			}
			a.New.Vendor = &ledger.ContractVendorTerms{ExpenseAccount: ne.value(), Location: nl.ref()}
			if a.Old != nil {
				a.Old.Vendor = &ledger.ContractVendorTerms{ExpenseAccount: oe.value(), Location: ol.ref()}
			}
			return nil
		})
	if err != nil {
		return fmt.Errorf("list vendor amendments: %w", err)
	}
	cond := `t.batch_id IN (SELECT x.batch_id FROM contract_vendor_amend x` + in + `)`
	err = loadVendorLines(ctx, q, "contract_vendor_amend_line", "batch_id", "t.side", cond, args,
		func(key int64, side string, l ledger.ContractVendorLine) error {
			a, aerr := amend(ledger.ContractBatchID(key))
			if aerr != nil {
				return aerr
			}
			t := a.New.Vendor
			if side == "old" && a.Old != nil {
				t = a.Old.Vendor
			}
			if t == nil {
				return fmt.Errorf("vendor amendment line %d refers to unexpected operation %d", l.ID, key)
			}
			t.Template = append(t.Template, l)
			return nil
		})
	if err != nil {
		return fmt.Errorf("list vendor amendment lines: %w", err)
	}
	return nil
}
