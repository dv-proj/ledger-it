package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ErrAccountNotFound - счета с заданным id нет.
var ErrAccountNotFound = errors.New("account not found")

// moveOffset - временное смещение границ переносимого поддерева: пока оно перенумеровывается, его строки
// не пересекаются с остальными, а ограничение lft >= 1 не нарушается.
const moveOffset = int64(1) << 40

// accountNode - положение счета в дереве и сведения, нужные для проверок изменения.
type accountNode struct {
	ID       ledger.AccountID
	Lft, Rgt int64
	Level    int64
	Code     ledger.AccountCode
	FullCode string
	Currency ledger.CurrencyID
	Kind     ledger.KindID
	// Trading - счет вида trading (торговый счет валюты или виртуальная группа торговых счетов): его код,
	// валюта, родитель и вид не меняются.
	Trading bool
	// Virtual - виртуальный счет: в проводках не используется.
	Virtual bool
	// Parent - ближайший предок; 0 у счета верхнего уровня.
	Parent ledger.AccountID
}

// bounds возвращает положение счета во вложенных множествах.
func (n accountNode) bounds() treeBounds {
	return treeBounds{ID: int64(n.ID), Lft: n.Lft, Rgt: n.Rgt, Level: n.Level}
}

// readAccountNode читает счет вместе с родителем; неизвестный id - ErrAccountNotFound.
func readAccountNode(ctx context.Context, q queryer, id ledger.AccountID) (accountNode, error) {
	n := accountNode{ID: id}
	err := q.QueryRowContext(ctx, `SELECT lft, rgt, level, code, full_code, currency_id, account_kind_id,
	        is_virtual FROM ledger_accounts WHERE id = ?`, int64(id)).
		Scan(&n.Lft, &n.Rgt, &n.Level, &n.Code, &n.FullCode, &n.Currency, &n.Kind, &n.Virtual)
	if errors.Is(err, sql.ErrNoRows) {
		return accountNode{}, fmt.Errorf("%w: id %d", ErrAccountNotFound, id)
	}
	if err != nil {
		return accountNode{}, fmt.Errorf("read account %d: %w", id, err)
	}
	n.Trading = n.Kind == ledger.KindTrading
	if n.Parent, err = readParentID(ctx, q, n.Lft, n.Rgt); err != nil {
		return accountNode{}, err
	}
	return n, nil
}

// readParentID возвращает ближайшего предка счета с границами [lft, rgt] или 0 для счета верхнего уровня.
func readParentID(ctx context.Context, q queryer, lft, rgt int64) (ledger.AccountID, error) {
	parent, err := parentIDIn(ctx, q, tableAccounts, lft, rgt)
	return ledger.AccountID(parent), err
}

// exists выполняет запрос вида "SELECT EXISTS (...)".
func exists(ctx context.Context, q queryer, query string, args ...any) (bool, error) {
	var res bool
	if err := q.QueryRowContext(ctx, query, args...).Scan(&res); err != nil {
		return false, fmt.Errorf("check existence: %w", err)
	}
	return res, nil
}

// hasOperations сообщает, есть ли проводки или ссылки складских журналов (счет шапки и счета строк) по счетам с границами
// в [lft, rgt] (то есть по счету и его поддереву).
func hasOperations(ctx context.Context, q queryer, lft, rgt int64) (bool, error) {
	return exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM ledger_trans t JOIN ledger_accounts a
	  ON a.id = t.ledger_account_id WHERE a.lft >= ? AND a.rgt <= ?)
	  OR EXISTS (SELECT 1 FROM ledger_accounts a WHERE a.lft >= ? AND a.rgt <= ? AND `+accountInInvent+`)`, lft, rgt, lft, rgt)
}

// hasExchanges сообщает, участвуют ли в обменах валюты счета с границами в [lft, rgt] (счет и его поддерево).
func hasExchanges(ctx context.Context, q queryer, lft, rgt int64) (bool, error) {
	return exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM exchange_table x JOIN ledger_accounts a
	  ON a.id IN (x.from_account_id, x.to_account_id) WHERE a.lft >= ? AND a.rgt <= ?)`, lft, rgt)
}

// CreateAccount добавляет счет последним потомком in.Parent (0 - последним счетом верхнего уровня) с нулевым
// остатком в одной транзакции. При любом нарушении возвращает все найденные и ничего не сохраняет.
func (s *Service) CreateAccount(ctx context.Context, in ledger.AccountInput) (ledger.Account, []ledger.Violation, error) {
	return s.saveAccount(ctx, 0, in)
}

// UpdateAccount изменяет код, название, валюту и родителя счета (с переносом поддерева) в одной транзакции;
// правила - в writeAccount. Неизвестный id - ErrAccountNotFound. При нарушениях возвращает их, ничего не меняя.
func (s *Service) UpdateAccount(ctx context.Context, id ledger.AccountID,
	in ledger.AccountInput) (ledger.Account, []ledger.Violation, error) {
	if id <= 0 {
		return ledger.Account{}, nil, fmt.Errorf("%w: id %d", ErrAccountNotFound, id)
	}
	return s.saveAccount(ctx, id, in)
}

// saveAccount создает (id == 0) или изменяет счет в одной транзакции и читает результат.
func (s *Service) saveAccount(ctx context.Context, id ledger.AccountID,
	in ledger.AccountInput) (ledger.Account, []ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return ledger.Account{}, nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return ledger.Account{}, nil, fmt.Errorf("begin account save: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	saved, vs, err := writeAccount(ctx, tx, id, in)
	if err != nil || len(vs) > 0 {
		return ledger.Account{}, vs, err
	}
	acc, err := readAccount(ctx, tx, saved)
	if err != nil {
		return ledger.Account{}, nil, err
	}
	if err = tx.Commit(); err != nil {
		return ledger.Account{}, nil, fmt.Errorf("commit account save: %w", err)
	}
	return acc, nil, nil
}

// readAccount читает счет в виде элемента списка, но без итогов по субсчетам: TotalBalance равен Balance.
func readAccount(ctx context.Context, q queryer, id ledger.AccountID) (ledger.Account, error) {
	var a ledger.Account
	var kind string
	if err := scanAccountRow(q.QueryRowContext(ctx, accountSelect+` WHERE a.id = ?`, int64(id)), &a.AccountRow, &kind); err != nil {
		return ledger.Account{}, fmt.Errorf("read account %d: %w", id, err)
	}
	a.Kind = ledger.KindID(kind)
	parent, err := readParentID(ctx, q, a.Lft, a.Rgt)
	if err != nil {
		return ledger.Account{}, err
	}
	a.ParentID, a.HasChildren, a.TotalBalance = parent, a.Rgt-a.Lft > 1, a.Balance
	return a, nil
}

// writeAccount проверяет и записывает счет в транзакции tx. Создание (id == 0): код, название, существующая
// валюта, существующий родитель, вид (у корня - существующий, у потомка - вид родителя), уникальный полный код.
// Изменение: те же проверки для новых значений, а также: валюта меняется, только пока нет проводок; у торгового
// счета не меняются код, валюта и родитель; перенос не в себя и не в потомка и в родителя того же вида; вид
// корня меняется (вместе с поддеревом), только пока в поддереве нет проводок; полные коды поддерева
// пересчитываются и не должны совпадать с чужими. При нарушениях ничего не записывает.
func writeAccount(ctx context.Context, tx *sql.Tx, id ledger.AccountID,
	in ledger.AccountInput) (ledger.AccountID, []ledger.Violation, error) {
	var cur accountNode
	if id != 0 {
		var err error
		if cur, err = readAccountNode(ctx, tx, id); err != nil {
			return 0, nil, err
		}
	}
	vs := ledger.AccountInputViolations(in)
	in.Name = strings.TrimSpace(in.Name)
	ok, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM currency WHERE id = ?)`, string(in.Currency))
	if err != nil {
		return 0, nil, err
	}
	if !ok {
		vs = append(vs, ledger.AccountCurrencyUnknown(in.Currency))
	}
	var parent accountNode // нулевое значение - счет верхнего уровня
	if in.Parent != 0 {
		switch parent, err = readAccountNode(ctx, tx, in.Parent); {
		case errors.Is(err, ErrAccountNotFound):
			vs = append(vs, ledger.AccountParentUnknown(in.Parent))
		case err != nil:
			return 0, nil, err
		case id != 0 && parent.Lft >= cur.Lft && parent.Rgt <= cur.Rgt:
			vs = append(vs, ledger.AccountParentCycle(id, in.Parent))
		}
	}
	if in.DefaultCounterparty != 0 {
		known, cerr := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM counterparty WHERE id = ?)`, int64(in.DefaultCounterparty))
		if cerr != nil {
			return 0, nil, cerr
		}
		if !known {
			vs = append(vs, ledger.AccountDefaultCounterpartyUnknown(in.DefaultCounterparty))
		}
	}
	parentOK := !hasKey(vs, ledger.KeyAccountParentUnknown, ledger.KeyAccountParentCycle)
	if id == 0 {
		return createAccount(ctx, tx, in, parent, parentOK, vs)
	}
	return updateAccount(ctx, tx, cur, in, parent, parentOK, vs)
}

// hasKey сообщает, есть ли среди нарушений одно из ключей keys.
func hasKey(vs []ledger.Violation, keys ...string) bool {
	for _, v := range vs {
		for _, k := range keys {
			if v.Key == k {
				return true
			}
		}
	}
	return false
}

// createAccount завершает создание: проверяет вид и уникальность полного кода и вставляет счет. vs - уже
// найденные нарушения, parentOK - родитель найден (или счет верхнего уровня).
func createAccount(ctx context.Context, tx *sql.Tx, in ledger.AccountInput, parent accountNode, parentOK bool,
	vs []ledger.Violation) (ledger.AccountID, []ledger.Violation, error) {
	kind := in.Kind
	switch {
	case in.Parent != 0 && parentOK:
		if in.Kind != "" && in.Kind != parent.Kind {
			vs = append(vs, ledger.AccountKindMismatch(in.Kind, parent.Kind))
		}
		kind = parent.Kind
	case in.Parent == 0:
		kvs, err := kindViolations(ctx, tx, in.Kind)
		if err != nil {
			return 0, nil, err
		}
		vs = append(vs, kvs...)
	}
	if parentOK && in.Code.Validate() == nil {
		full := childFullCode(parent, in.Code)
		taken, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE full_code = ?)`, full)
		if err != nil {
			return 0, nil, err
		}
		if taken {
			vs = append(vs, ledger.AccountCodeDuplicate(ledger.FieldAccountCode, full))
		}
	}
	if kind == ledger.KindTrading && !hasKey(vs, ledger.KeyAccountCurrencyUnknown) {
		dup, err := tradingAccountOf(ctx, tx, in.Currency)
		if err != nil {
			return 0, nil, err
		}
		if dup != 0 {
			vs = append(vs, ledger.AccountTradingDuplicate(ledger.FieldAccountCurrency, in.Currency))
		}
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	id, err := insertChildAccount(ctx, tx, in.Parent, newAccount{Code: in.Code, Name: in.Name, Currency: in.Currency, Kind: kind,
		CounterpartyRequired: in.CounterpartyRequired, MoneyAccount: in.MoneyAccount, DefaultCounterparty: in.DefaultCounterparty})
	return id, nil, err
}

// kindViolations проверяет, что вид корневого счета существует.
func kindViolations(ctx context.Context, q queryer, kind ledger.KindID) ([]ledger.Violation, error) {
	ok, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM account_kind WHERE id = ?)`, string(kind))
	if err != nil {
		return nil, err
	}
	if !ok {
		return []ledger.Violation{ledger.AccountKindUnknown(kind)}, nil
	}
	return nil, nil
}

// childFullCode возвращает полный код потомка parent с сегментом code (parent нулевой - счет верхнего уровня).
func childFullCode(parent accountNode, code ledger.AccountCode) string {
	if parent.ID == 0 {
		return string(code)
	}
	return parent.FullCode + ledger.FullCodeSeparator + string(code)
}

// subtreeNode - узел поддерева (счет или контрагент) с полным кодом.
type subtreeNode struct {
	ID       int64
	FullCode string
}

// readSubtree читает счет cur и всех его потомков в порядке lft.
func readSubtree(ctx context.Context, q rowQueryer, cur accountNode) ([]subtreeNode, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, full_code FROM ledger_accounts WHERE lft >= ? AND rgt <= ? ORDER BY lft`,
		cur.Lft, cur.Rgt)
	if err != nil {
		return nil, fmt.Errorf("read account subtree: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var res []subtreeNode
	for rows.Next() {
		var n subtreeNode
		if err = rows.Scan(&n.ID, &n.FullCode); err != nil {
			return nil, fmt.Errorf("scan account subtree: %w", err)
		}
		res = append(res, n)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("read account subtree: %w", err)
	}
	return res, nil
}

// updateAccount завершает изменение счета cur: проверяет блокировки, вид и уникальность полных кодов
// поддерева и записывает изменения. parent - новый родитель (нулевой - верхний уровень).
func updateAccount(ctx context.Context, tx *sql.Tx, cur accountNode, in ledger.AccountInput, parent accountNode,
	parentOK bool, vs []ledger.Violation) (ledger.AccountID, []ledger.Violation, error) {
	lockVs, err := lockViolations(ctx, tx, cur, in)
	if err != nil {
		return 0, nil, err
	}
	newKind, kindVs, err := updatedKind(ctx, tx, cur, in, parent, parentOK, in.Parent != cur.Parent)
	if err != nil {
		return 0, nil, err
	}
	vs = append(append(vs, lockVs...), kindVs...)
	var renames []subtreeNode
	if parentOK && in.Code.Validate() == nil {
		var dupVs []ledger.Violation
		if renames, dupVs, err = subtreeRenames(ctx, tx, cur, in, parent); err != nil {
			return 0, nil, err
		}
		vs = append(vs, dupVs...)
	}
	if len(vs) > 0 {
		return 0, vs, nil
	}
	if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET code = ?, name = ?, currency_id = ?, counterparty_required = ?,
	  money_account = ?, default_counterparty_id = ? WHERE id = ?`, string(in.Code), in.Name, string(in.Currency),
		in.CounterpartyRequired.DBValue(), in.MoneyAccount.DBValue(),
		nullableID(int64(in.DefaultCounterparty)), int64(cur.ID)); err != nil {
		return 0, nil, fmt.Errorf("update account %d: %w", cur.ID, err)
	}
	if newKind != cur.Kind {
		if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET account_kind_id = ? WHERE lft >= ? AND rgt <= ?`,
			string(newKind), cur.Lft, cur.Rgt); err != nil {
			return 0, nil, fmt.Errorf("update kind of account %d subtree: %w", cur.ID, err)
		}
	}
	if in.Parent != cur.Parent {
		if err = moveSubtree(ctx, tx, cur, parent); err != nil {
			return 0, nil, err
		}
	}
	for _, n := range renames {
		if _, err = tx.ExecContext(ctx, `UPDATE ledger_accounts SET full_code = ? WHERE id = ?`, n.FullCode, n.ID); err != nil {
			return 0, nil, fmt.Errorf("update full code of account %d: %w", n.ID, err)
		}
	}
	return cur.ID, nil, nil
}

// lockViolations проверяет блокировки изменения: у счета вида trading (торгового счета валюты и группы
// торговых счетов) не меняются код, валюта, родитель и вид, а торговому счету валюты не задается признак
// "контрагент обязателен";
// валюта обычного счета не меняется, пока по нему есть проводки или он участвует в обмене валюты
// или в складском журнале (в БД защищено составными внешними ключами и триггером exchange_table_account_currency_update).
func lockViolations(ctx context.Context, tx *sql.Tx, cur accountNode, in ledger.AccountInput) ([]ledger.Violation, error) {
	changedCode, changedCurrency, changedParent := in.Code != cur.Code, in.Currency != cur.Currency, in.Parent != cur.Parent
	var vs []ledger.Violation
	if cur.Trading {
		for _, f := range []struct {
			changed bool
			field   string
		}{{changedCode, ledger.FieldAccountCode}, {changedCurrency, ledger.FieldAccountCurrency},
			{changedParent, ledger.FieldAccountParent},
			{cur.Parent == 0 && !changedParent && in.Kind != "" && in.Kind != cur.Kind, ledger.FieldAccountKind}} {
			if f.changed {
				vs = append(vs, ledger.AccountTradingLocked(f.field, cur.ID))
			}
		}
		// Признак "да" запрещен только торговому счету валюты; виртуальной группе он допустим.
		if in.CounterpartyRequired == ledger.FlagYes && !cur.Virtual {
			vs = append(vs, ledger.AccountCounterpartyTrading(cur.ID))
		}
		return vs, nil
	}
	if !changedCurrency {
		return nil, nil
	}
	locked, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_trans WHERE ledger_account_id = ?)
	  OR EXISTS (SELECT 1 FROM exchange_table WHERE from_account_id = ? OR to_account_id = ?)
	  OR EXISTS (SELECT 1 FROM invent_journal WHERE from_account_id = ? OR to_account_id = ?)
	  OR EXISTS (SELECT 1 FROM invent_trans WHERE ledger_account_id = ?)
	  OR EXISTS (SELECT 1 FROM purch_table WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM purch_line WHERE ledger_account_id = ?)
	  OR EXISTS (SELECT 1 FROM sales_table WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM sales_line WHERE ledger_account_id = ? OR stock_account_id = ?)
	  OR EXISTS (SELECT 1 FROM contract_batch WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM contract_trans WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM contract_salary_account WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM account_movement_table WHERE account_id = ?)
	  OR EXISTS (SELECT 1 FROM account_movement_trans WHERE account_id = ?)`,
		int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID),
		int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID), int64(cur.ID),
		int64(cur.ID), int64(cur.ID))
	if err != nil {
		return nil, err
	}
	if locked {
		vs = append(vs, ledger.AccountCurrencyLocked(cur.ID))
	}
	return vs, nil
}

// subtreeRenames возвращает новые полные коды поддерева cur после смены кода и (или) родителя (замена
// префикса пути, а не подстроки) и нарушения: новый полный код не должен совпадать с кодом счета вне поддерева.
// Без смены кода и родителя возвращает пустой результат.
func subtreeRenames(ctx context.Context, tx *sql.Tx, cur accountNode, in ledger.AccountInput,
	parent accountNode) ([]subtreeNode, []ledger.Violation, error) {
	changedCode := in.Code != cur.Code
	if !changedCode && in.Parent == cur.Parent {
		return nil, nil, nil
	}
	field := ledger.FieldAccountParent
	if changedCode {
		field = ledger.FieldAccountCode
	}
	subtree, err := readSubtree(ctx, tx, cur)
	if err != nil {
		return nil, nil, err
	}
	newRoot := childFullCode(parent, in.Code)
	var vs []ledger.Violation
	for i, n := range subtree {
		subtree[i].FullCode = newRoot + strings.TrimPrefix(n.FullCode, cur.FullCode)
		var taken bool
		if taken, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_accounts WHERE full_code = ?
		  AND NOT (lft >= ? AND rgt <= ?))`, subtree[i].FullCode, cur.Lft, cur.Rgt); err != nil {
			return nil, nil, err
		}
		if taken {
			vs = append(vs, ledger.AccountCodeDuplicate(field, subtree[i].FullCode))
		}
	}
	return subtree, vs, nil
}

// updatedKind возвращает вид поддерева после изменения и нарушения вида. Вид потомка берется от родителя:
// при переносе под нового родителя он должен совпадать с видом поддерева, иначе kind_id игнорируется.
// Вид счета верхнего уровня (в том числе после переноса наверх) меняется на in.Kind, если тот не пуст,
// существует и в поддереве нет проводок; смена на trading - еще и без второго торгового счета валюты.
func updatedKind(ctx context.Context, tx *sql.Tx, cur accountNode, in ledger.AccountInput, parent accountNode,
	parentOK, changedParent bool) (ledger.KindID, []ledger.Violation, error) {
	switch {
	case !parentOK:
		return cur.Kind, nil, nil
	case in.Parent != 0:
		if changedParent && parent.Kind != cur.Kind {
			return cur.Kind, []ledger.Violation{ledger.AccountKindMismatch(cur.Kind, parent.Kind)}, nil
		}
		return cur.Kind, nil, nil
	case in.Kind == "" || in.Kind == cur.Kind:
		return cur.Kind, nil, nil
	}
	vs, err := newRootKindViolations(ctx, tx, cur, in.Kind)
	if err != nil || len(vs) > 0 {
		return cur.Kind, vs, err
	}
	used, err := hasOperations(ctx, tx, cur.Lft, cur.Rgt)
	if err != nil {
		return cur.Kind, nil, err
	}
	if !used {
		if used, err = hasExchanges(ctx, tx, cur.Lft, cur.Rgt); err != nil {
			return cur.Kind, nil, err
		}
	}
	if used {
		return cur.Kind, []ledger.Violation{ledger.AccountKindMismatch(in.Kind, cur.Kind)}, nil
	}
	if in.Kind == ledger.KindTrading {
		// Торговый счет не бывает счетом по умолчанию контрагента и группы номенклатуры (журнал учтен в used).
		var referenced bool
		if referenced, err = exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_accounts a WHERE a.lft >= ? AND a.rgt <= ?
		  AND (EXISTS (SELECT 1 FROM counterparty c WHERE c.income_account_id = a.id OR c.writeoff_account_id = a.id)
		       OR EXISTS (SELECT 1 FROM item_group g WHERE g.default_ledger_account_id = a.id
		                  OR g.expense_account_id = a.id OR g.income_account_id = a.id
		                  OR g.cost_account_id = a.id)))`, cur.Lft, cur.Rgt); err != nil {
			return cur.Kind, nil, err
		}
		if referenced {
			return cur.Kind, []ledger.Violation{ledger.AccountKindReferenced(cur.ID)}, nil
		}
		// Счета поддерева станут торговыми счетами своих валют.
		if vs, err = tradingDuplicates(ctx, tx, cur, in.Currency); err != nil || len(vs) > 0 {
			return cur.Kind, vs, err
		}
	}
	return in.Kind, nil, nil
}

// newRootKindViolations проверяет новый вид kind корня cur: вид существует, а счет итога закрытия периода в поддереве
// остается вида equity (в БД - триггер period_close_setting_account_kind_update).
func newRootKindViolations(ctx context.Context, tx *sql.Tx, cur accountNode, kind ledger.KindID) ([]ledger.Violation, error) {
	vs, err := kindViolations(ctx, tx, kind)
	if err != nil || len(vs) > 0 || kind == ledger.KindEquity {
		return vs, err
	}
	closing, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM ledger_accounts a JOIN period_close_setting s
	  ON a.id IN (s.income_account_id, s.expense_account_id) WHERE a.lft >= ? AND a.rgt <= ?)`, cur.Lft, cur.Rgt)
	if err != nil || !closing {
		return nil, err
	}
	return []ledger.Violation{ledger.AccountKindPeriodClose(cur.ID)}, nil
}

// moveSubtree переносит поддерево счета cur последним потомком parent (нулевой parent - после последнего
// корня); подробности - в moveNested. Полные коды не меняются. Родитель не должен лежать в поддереве.
func moveSubtree(ctx context.Context, tx *sql.Tx, cur accountNode, parent accountNode) error {
	return moveNested(ctx, tx, tableAccounts, cur.bounds(), parent.bounds())
}

// DeleteAccount удаляет счет без субсчетов и без проводок и закрывает дыру в нумерации вложенных множеств
// в одной транзакции. Иначе возвращает нарушения (поле "id") и ничего не меняет. Неизвестный id -
// ErrAccountNotFound. Торговый счет удаляется по тем же правилам (недостающий создается заново при проведении
// и при открытии БД).
func (s *Service) DeleteAccount(ctx context.Context, id ledger.AccountID) ([]ledger.Violation, error) {
	db := s.DB()
	if db == nil {
		return nil, ErrNoDatabase
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin account delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // после Commit ничего не делает
	cur, err := readAccountNode(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	var vs []ledger.Violation
	if cur.Rgt-cur.Lft > 1 {
		vs = append(vs, ledger.AccountHasChildren(id))
	}
	used, err := hasOperations(ctx, tx, cur.Lft, cur.Rgt)
	if err != nil {
		return nil, err
	}
	if used {
		vs = append(vs, ledger.AccountHasOperations(id))
	}
	inExchange, err := hasExchanges(ctx, tx, cur.Lft, cur.Rgt)
	if err != nil {
		return nil, err
	}
	if inExchange {
		vs = append(vs, ledger.AccountHasExchange(id))
	}
	defaultVs, err := accountDefaultViolations(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	vs = append(vs, defaultVs...)
	if len(vs) > 0 {
		return vs, nil
	}
	if err = deleteAccountNode(ctx, tx, cur); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit account delete: %w", err)
	}
	return nil, nil
}

// accountDefaultViolations возвращает нарушения удаления счета id, заданного счетом источника поступлений или
// счетом списания контрагента либо счетом учета по умолчанию группы номенклатуры (по одному нарушению с полным кодом первого
// контрагента или группы в порядке обхода дерева), а также счетом итога закрытия периода.
func accountDefaultViolations(ctx context.Context, q queryer, id ledger.AccountID) ([]ledger.Violation, error) {
	var vs []ledger.Violation
	var full string
	switch err := q.QueryRowContext(ctx, `SELECT full_code FROM counterparty WHERE income_account_id = ?
	  ORDER BY lft LIMIT 1`, int64(id)).Scan(&full); {
	case err == nil:
		vs = append(vs, ledger.AccountIncomeOfCounterparty(id, full))
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check income account %d: %w", id, err)
	}
	switch err := q.QueryRowContext(ctx, `SELECT full_code FROM counterparty WHERE writeoff_account_id = ?
	  ORDER BY lft LIMIT 1`, int64(id)).Scan(&full); {
	case err == nil:
		vs = append(vs, ledger.AccountWriteoffOfCounterparty(id, full))
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check writeoff account %d: %w", id, err)
	}
	switch err := q.QueryRowContext(ctx, `SELECT full_code FROM item_group WHERE default_ledger_account_id = ?
	  ORDER BY lft LIMIT 1`, int64(id)).Scan(&full); {
	case err == nil:
		vs = append(vs, ledger.AccountDefaultOfItemGroup(id, full))
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("check default account %d: %w", id, err)
	}
	closing, err := exists(ctx, q, `SELECT EXISTS (SELECT 1 FROM period_close_setting
	  WHERE income_account_id = ? OR expense_account_id = ?)`, int64(id), int64(id))
	if err != nil {
		return nil, err
	}
	if closing {
		vs = append(vs, ledger.AccountPeriodClose(id))
	}
	return vs, nil
}

// deleteAccountNode удаляет счет-лист n и закрывает дыру в нумерации вложенных множеств.
func deleteAccountNode(ctx context.Context, tx *sql.Tx, n accountNode) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM ledger_accounts WHERE id = ?`, int64(n.ID)); err != nil {
		return fmt.Errorf("delete account %d: %w", n.ID, err)
	}
	if err := closeGapAfterDelete(ctx, tx, tableAccounts, n.Rgt); err != nil {
		return fmt.Errorf("delete account %d: %w", n.ID, err)
	}
	return nil
}

// tradingDuplicates проверяет смену вида поддерева cur на trading: каждый его не виртуальный счет станет
// торговым счетом своей валюты (у корня - currency), поэтому валюта не должна повторяться в поддереве и не
// должна иметь торгового счета вне его.
func tradingDuplicates(ctx context.Context, tx *sql.Tx, cur accountNode, currency ledger.CurrencyID) ([]ledger.Violation, error) {
	var dup ledger.CurrencyID
	err := tx.QueryRowContext(ctx, `SELECT c FROM (
		SELECT CASE WHEN a.id = ? THEN ? ELSE a.currency_id END AS c FROM ledger_accounts a
		WHERE a.lft >= ? AND a.rgt <= ? AND a.is_virtual = 0) s
		GROUP BY c
		HAVING count(*) > 1 OR EXISTS (SELECT 1 FROM ledger_accounts a WHERE `+isTradingAccount+` AND a.currency_id = s.c
		       AND NOT (a.lft >= ? AND a.rgt <= ?))
		ORDER BY c LIMIT 1`, int64(cur.ID), string(currency), cur.Lft, cur.Rgt, cur.Lft, cur.Rgt).Scan(&dup)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("check trading accounts of subtree %d: %w", cur.ID, err)
	}
	return []ledger.Violation{ledger.AccountTradingDuplicate(ledger.FieldAccountKind, dup)}, nil
}
