package database

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// fullDump возвращает содержимое всех таблиц БД: по нему проверяется, что отклоненное удаление ничего не меняет.
func (e *testEnv) fullDump() string {
	e.t.Helper()
	db := e.svc.DB()
	rows, err := db.QueryContext(e.ctx, `SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		e.t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			e.t.Fatal(err)
		}
		tables = append(tables, name)
	}
	_ = rows.Close()
	var b strings.Builder
	for _, table := range tables {
		b.WriteString("#" + table + ":")
		r, qerr := db.QueryContext(e.ctx, `SELECT * FROM `+table+` ORDER BY 1, 2`)
		if qerr != nil {
			e.t.Fatal(qerr)
		}
		cols, _ := r.Columns()
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err = r.Scan(ptrs...); err != nil {
				e.t.Fatal(err)
			}
			fmt.Fprintf(&b, "%v;", vals)
		}
		_ = r.Close()
	}
	return b.String()
}

// refCounts возвращает число строк каждой ссылки accountRefs ("таблица.столбец") на счет id.
func (e *testEnv) refCounts(id ledger.AccountID) map[string]int64 {
	e.t.Helper()
	res := map[string]int64{}
	for _, r := range accountRefs {
		res[r.table+"."+r.column] = e.queryInt(`SELECT count(*) FROM `+r.table+` WHERE `+r.column+` = ?`, int64(id))
	}
	return res
}

// accountStocks возвращает остатки складов счета id одной строкой "номенклатура/склад/количество/сумма;...".
func (e *testEnv) accountStocks(id ledger.AccountID) string {
	e.t.Helper()
	return e.queryStr(`SELECT ifnull(group_concat(item_id || '/' || location_id || '/' || qty || '/' || amount, ';'), '')
	  FROM (SELECT s.* FROM item_stocks s JOIN location l ON l.id = s.location_id WHERE l.account_id = ? ORDER BY 1, 2)`, int64(id))
}

// deleteOK удаляет счет с переносом и проверяет отсутствие нарушений, инварианты дерева и снятие признака обхода.
func (e *testEnv) deleteOK(id, target ledger.AccountID) {
	e.t.Helper()
	vs, err := e.svc.DeleteAccount(e.ctx, id, target)
	if err != nil || len(vs) > 0 {
		e.t.Fatalf("delete account %d to %d: violations = %+v, err = %v", id, target, vs, err)
	}
	assertNestedSet(e.t, e)
	if e.queryInt(`SELECT count(*) FROM ledger_accounts WHERE id = ?`, int64(id)) != 0 {
		e.t.Fatalf("account %d still exists", id)
	}
	if e.queryInt(`SELECT count(*) FROM ledger_auto_bypass`) != 0 {
		e.t.Fatal("the bypass flag is left set")
	}
}

// deleteRejected удаляет счет, ожидая нарушения, и проверяет, что БД не изменилась.
func (e *testEnv) deleteRejected(id, target ledger.AccountID) []ledger.Violation {
	e.t.Helper()
	before := e.fullDump()
	vs, err := e.svc.DeleteAccount(e.ctx, id, target)
	if err != nil || len(vs) == 0 {
		e.t.Fatalf("delete account %d to %d: violations = %+v, err = %v, want violations", id, target, vs, err)
	}
	if after := e.fullDump(); after != before {
		e.t.Errorf("the database changed after a rejected delete of account %d", id)
	}
	return vs
}

// usage возвращает сводку использования счета в виде "ключ=число" и признаки.
func (e *testEnv) usage(id ledger.AccountID) (items []string, needs, postable bool, warnings []ledger.Violation) {
	e.t.Helper()
	u, err := e.svc.GetAccountUsage(e.ctx, id)
	if err != nil {
		e.t.Fatalf("usage of %d: %v", id, err)
	}
	for _, it := range u.Items {
		items = append(items, strings.TrimPrefix(it.LabelKey, "account_usage.")+"="+strconv.FormatInt(it.Count, 10))
	}
	return items, u.NeedsTarget, u.NeedsPostableTarget, u.Warnings
}

// Каждый внешний ключ на ledger_accounts переносится удалением: новая миграция со ссылкой на счет должна попасть в
// accountRefs, иначе удаление с переносом упадет на ограничении.
func TestAccountRefsCoverForeignKeys(t *testing.T) {
	env := newTestEnv(t)
	env.create("fk.ledgerit", env.params(), Options{})
	rows, err := env.svc.DB().QueryContext(env.ctx, `SELECT m.name, p."from", p."to" FROM sqlite_master m,
	  pragma_foreign_key_list(m.name) p WHERE m.type = 'table' AND p."table" = 'ledger_accounts' ORDER BY 1, 2`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var fks []string
	for rows.Next() {
		var table, from, to string
		if err = rows.Scan(&table, &from, &to); err != nil {
			t.Fatal(err)
		}
		switch to {
		case "id":
			fks = append(fks, table+"."+from)
		case "currency_id": // вторая часть составного ключа (счет, валюта): валюта целевого счета та же
		default:
			t.Errorf("foreign key %s.%s references ledger_accounts.%s", table, from, to)
		}
	}
	var handled []string
	for _, r := range accountRefs {
		handled = append(handled, r.table+"."+r.column)
	}
	slices.Sort(fks)
	slices.Sort(handled)
	if !slices.Equal(fks, slices.Compact(slices.Clone(handled))) || len(handled) != len(slices.Compact(slices.Clone(handled))) {
		t.Errorf("foreign keys to ledger_accounts:\n%v\nhandled by the account transfer:\n%v", fks, handled)
	}
}

// addLoanAmend добавляет проведенное изменение условий кредитного договора (в тестовых данных его нет), чтобы перенос
// затронул и contract_loan_amend.
func addLoanAmend(t *testing.T, env *testEnv) {
	t.Helper()
	env.inTx(func(tx *sql.Tx) {
		for _, q := range []string{`INSERT INTO ledger_auto_bypass (id) VALUES (1)`,
			`INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, date_time, posted)
			 SELECT contract_id, 'loan', currency_id, 'amend', 20260110100000, 0 FROM contract_loan ORDER BY contract_id LIMIT 1`,
			`INSERT INTO contract_amend (batch_id) VALUES (last_insert_rowid())`,
			`INSERT INTO contract_loan_amend (batch_id, currency_id, new_rate, old_rate, new_amount, old_amount,
			   new_payments_count, old_payments_count, new_repayment_kind_id, old_repayment_kind_id, new_interest_account_id,
			   old_interest_account_id, new_payment_account_id, old_payment_account_id, new_period_kind, new_day_no,
			   old_period_kind, old_day_no)
			 SELECT (SELECT max(batch_id) FROM contract_amend), l.currency_id, 100, 100, 1000, 1000, 2, 2, l.repayment_kind_id,
			   l.repayment_kind_id, l.interest_account_id, l.interest_account_id, l.payment_account_id, l.payment_account_id,
			   'month', 1, 'month', 1 FROM contract_loan l ORDER BY l.contract_id LIMIT 1`,
			`UPDATE contract_batch SET posted = 1 WHERE id = (SELECT max(batch_id) FROM contract_amend)`,
			`DELETE FROM ledger_auto_bypass`} {
			if _, err := tx.ExecContext(env.ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	})
}

// addVendorContract добавляет договор с поставщиком (в тестовых данных его нет) с проведенным изменением условий, чтобы
// перенос затронул и contract_vendor, и contract_vendor_amend. Счет баланса - первый счет активов, счет издержек - первый
// счет издержек в валюте договора.
func addVendorContract(t *testing.T, env *testEnv) {
	t.Helper()
	env.inTx(func(tx *sql.Tx) {
		for _, q := range []string{`INSERT INTO ledger_auto_bypass (id) VALUES (1)`,
			`INSERT INTO contract_table (counterparty_id, kind_id, state_id, currency_id)
			 SELECT min(id), 'vendor', 'open', (SELECT default_currency_id FROM settings) FROM counterparty`,
			`INSERT INTO contract_vendor (contract_id, currency_id, balance_account_id, expense_account_id)
			 SELECT d.id, d.currency_id,
			   (SELECT min(id) FROM ledger_accounts WHERE account_kind_id = 'assets' AND is_virtual = 0 AND currency_id = d.currency_id),
			   (SELECT min(id) FROM ledger_accounts WHERE account_kind_id = 'expenses' AND is_virtual = 0 AND currency_id = d.currency_id)
			 FROM contract_table d WHERE d.kind_id = 'vendor'`,
			`INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, date_time, posted)
			 SELECT id, 'vendor', currency_id, 'amend', 20260110100000, 0 FROM contract_table WHERE kind_id = 'vendor'`,
			`INSERT INTO contract_amend (batch_id) VALUES (last_insert_rowid())`,
			`INSERT INTO contract_vendor_amend (batch_id, currency_id, new_expense_account_id, old_expense_account_id)
			 SELECT (SELECT max(batch_id) FROM contract_amend), v.currency_id, v.expense_account_id, v.expense_account_id
			 FROM contract_vendor v`,
			`UPDATE contract_batch SET posted = 1 WHERE id = (SELECT max(batch_id) FROM contract_amend)`,
			`DELETE FROM ledger_auto_bypass`} {
			if _, err := tx.ExecContext(env.ctx, q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	})
}

// На тестовых данных каждая ссылка на счет переносится на новый счет того же вида и валюты: число строк каждой ссылки
// переходит к целевому счету целиком, проводки не теряются, остаток и складские остатки переходят, субсчета
// переподчиняются.
func TestDeleteAccountMovesEveryReference(t *testing.T) {
	env := accountEnv(t)
	addLoanAmend(t, env)
	addVendorContract(t, env)
	totals := `SELECT (SELECT count(*) || '/' || sum(amount) FROM ledger_trans) || '|' ||
	  (SELECT count(*) || '/' || sum(posted) FROM ledger_batch) || '|' ||
	  (SELECT group_concat(c || ':' || s, ',') FROM (SELECT currency_id AS c, sum(balance) AS s FROM ledger_accounts
	   GROUP BY currency_id ORDER BY 1)) || '|' ||
	  (SELECT ifnull(sum(qty), 0) || '/' || ifnull(sum(amount), 0) FROM item_stocks)`
	seen := map[string]bool{}
	for i := 0; ; i++ {
		var next *accountRef
		for j := range accountRefs {
			if r := accountRefs[j]; !seen[r.table+"."+r.column] {
				next = &accountRefs[j]
				break
			}
		}
		if next == nil {
			break
		}
		key := next.table + "." + next.column
		del := ledger.AccountID(env.queryInt(`SELECT ifnull(min(r.` + next.column + `), 0) FROM ` + next.table + ` r
		  JOIN ledger_accounts a ON a.id = r.` + next.column + ` WHERE a.account_kind_id <> 'trading'`))
		if del == 0 {
			t.Fatalf("no test data for %s", key)
		}
		var kind ledger.KindID
		var cur ledger.CurrencyID
		var rgt, lft, bal int64
		if err := env.svc.DB().QueryRowContext(env.ctx, `SELECT account_kind_id, currency_id, lft, rgt, balance
		  FROM ledger_accounts WHERE id = ?`, int64(del)).Scan(&kind, &cur, &lft, &rgt, &bal); err != nil {
			t.Fatal(err)
		}
		children := env.queryStr(`SELECT ifnull(group_concat(c.code, ','), '') FROM ledger_accounts p JOIN ledger_accounts c
		  ON c.lft > p.lft AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = ? ORDER BY c.lft`, int64(del))
		stocks := env.accountStocks(del)
		before := env.refCounts(del)
		items, needs, postable, _ := env.usage(del)
		if !needs || !postable || len(items) == 0 {
			t.Errorf("%s: usage of %d = %v, %v, %v", key, del, items, needs, postable)
		}
		target := env.createOK(ledger.AccountInput{Code: ledger.AccountCode(fmt.Sprintf("XFER%d", i)), Name: "Target",
			Currency: cur, Kind: kind}).ID
		wantTotals := env.queryStr(totals)
		env.deleteOK(del, target)
		if got := env.refCounts(target); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: references of target %d = %v, want %v", key, target, got, before)
		}
		for ref, n := range before {
			if n > 0 {
				seen[ref] = true
			}
		}
		if !seen[key] {
			t.Fatalf("%s: account %d had no such reference", key, del)
		}
		if got := env.queryStr(totals); got != wantTotals {
			t.Errorf("%s: totals = %q, want %q", key, got, wantTotals)
		}
		if got := env.queryInt(`SELECT balance FROM ledger_accounts WHERE id = ?`, int64(target)); got != bal {
			t.Errorf("%s: target balance = %d, want %d", key, got, bal)
		}
		if got := env.queryStr(`SELECT ifnull(group_concat(c.code, ','), '') FROM ledger_accounts p JOIN ledger_accounts c
		  ON c.lft > p.lft AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = ? ORDER BY c.lft`, int64(target)); got != children {
			t.Errorf("%s: target children = %q, want %q", key, got, children)
		}
		if got := env.accountStocks(target); got != stocks {
			t.Errorf("%s: target stocks = %q, want %q", key, got, stocks)
		}
	}
	// Проведенные документы остаются проведенными и после переноса проводятся заново (отмена и проведение) без ошибок.
	if n := env.queryInt(`SELECT count(*) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE b.posted = 1 AND t.ledger_account_id IN (SELECT id FROM ledger_accounts WHERE full_code LIKE 'XFER%')`); n == 0 {
		t.Error("no posted lines were moved")
	}
}

// Перенос на существующий счет: проводки (проведенные и черновики), остаток, склады счета вместе с их остатками
// (смена счета склада с остатками разрешена только переносом), переподчинение субсчетов с поддеревьями и пересчетом
// полных кодов.
func TestDeleteAccountTransfer(t *testing.T) {
	env := accountEnv(t)
	env.freshAccounts("Q", "Q~D", "Q~D~A", "Q~D~A~X", "Q~D~B", "Q~T", "Q~T~C")
	del, target := env.accountID("Q~D"), env.accountID("Q~T")
	posted := env.newBatch(accLine(del, 300), env.line(cCash, -300))
	env.post(posted)
	env.newBatch(accLine(del, 50), env.line(cCash, -50))
	env.post(env.newBatch(accLine(target, 20), env.line(cCash, -20)))
	item := env.goods(env.createGroup("QG").ID, "QPen").ID
	var locs []ledger.LocationID
	for _, code := range []string{"L1", "L2"} {
		loc, vs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: code, Name: "Location " + code, Account: del})
		if err != nil || len(vs) > 0 {
			t.Fatal(vs, err)
		}
		locs = append(locs, loc.ID)
	}
	for i, s := range []struct{ qty, amount int64 }{{2, 200}, {5, 50}} {
		if err := env.putStock(item, locs[i], "USD", s.qty, s.amount); err != nil {
			t.Fatal(err)
		}
	}
	stocks := env.accountStocks(del)
	items, needs, postable, warnings := env.usage(del)
	if want := []string{"ledger_posted=1", "ledger_draft=1", "locations=2", "subaccounts=3"}; !reflect.DeepEqual(items, want) ||
		!needs || !postable || len(warnings) != 0 {
		t.Errorf("usage = %v, %v, %v, %v, want %v", items, needs, postable, warnings, want)
	}
	balD, balT := env.balance("Q~D"), env.balance("Q~T")
	if balD != 300 || balT != 20 {
		t.Fatalf("balances = %d, %d", balD, balT)
	}
	env.deleteOK(del, target)
	if got, want := env.subtreeOf("Q~T"), []string{ind(1, "Q~T"), ind(2, "Q~T~C"), ind(2, "Q~T~A"), ind(3, "Q~T~A~X"),
		ind(2, "Q~T~B")}; !reflect.DeepEqual(got, want) {
		t.Errorf("target subtree = %v, want %v", got, want)
	}
	if got := env.balance("Q~T"); got != balD+balT {
		t.Errorf("target balance = %d, want %d", got, balD+balT)
	}
	if got := env.queryStr(`SELECT group_concat(b.posted || ':' || t.amount, ',') FROM (SELECT * FROM ledger_trans ORDER BY id) t
	  JOIN ledger_batch b ON b.id = t.ledger_batch_id WHERE t.ledger_account_id = ?`, int64(target)); got != "1:300,0:50,1:20" {
		t.Errorf("target lines = %q", got)
	}
	// Склады переходят на целевой счет вместе с остатками.
	if got := env.queryInt(`SELECT count(*) FROM location WHERE account_id = ?`, int64(target)); got != 2 {
		t.Errorf("locations on the target = %d, want 2", got)
	}
	if got := env.accountStocks(target); got != stocks || stocks == "" {
		t.Errorf("target stocks = %q, want %q", got, stocks)
	}
	// Проводка проведенной операции на целевом счете снимается и проводится как обычно.
	env.unpost(posted)
	env.post(posted)
	if got := env.balance("Q~T"); got != balD+balT {
		t.Errorf("target balance after reposting = %d", got)
	}
	// Неизвестный счет.
	if _, err := env.svc.GetAccountUsage(env.ctx, 99999); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("usage of an unknown account: err = %v", err)
	}
	if _, err := env.svc.DeleteAccount(env.ctx, 99999, target); !errors.Is(err, ErrAccountNotFound) {
		t.Errorf("delete an unknown account: err = %v", err)
	}
}

// accLine создает проводку по счету id.
func accLine(id ledger.AccountID, amount ledger.Amount) ledger.BatchLineInput {
	return ledger.BatchLineInput{AccountID: id, Amount: amount}
}

// Переподчинение под родителя удаляемого счета: новые полные коды совпадают со старыми кодами удаляемого счета и еще
// не переименованных субсчетов, но не с чужими.
func TestDeleteAccountReparentToParent(t *testing.T) {
	env := accountEnv(t)
	env.freshAccounts("Q", "Q~D", "Q~D~D", "Q~D~D~Z", "Q~D~Z")
	env.deleteOK(env.accountID("Q~D"), env.accountID("Q"))
	if got, want := env.subtreeOf("Q"), []string{ind(0, "Q"), ind(1, "Q~D"), ind(2, "Q~D~Z"), ind(1, "Q~Z")}; !reflect.DeepEqual(got, want) {
		t.Errorf("subtree = %v, want %v", got, want)
	}
}

// Нарушения целевого счета и самого удаляемого счета: ничего не меняется.
func TestDeleteAccountTargetViolations(t *testing.T) {
	env := accountEnv(t)
	env.freshAccounts("Q", "Q~D", "Q~D~A", "Q~T", "Q~T~A", "Q~G", "Q~P", "Q~P~1")
	env.createOK(ledger.AccountInput{Code: "QE", Name: "Euro", Currency: "EUR", Kind: ledger.KindAssets})
	env.createOK(ledger.AccountInput{Code: "QL", Name: "Liability", Currency: "USD", Kind: ledger.KindLiabilities})
	if err := env.exec(`UPDATE ledger_accounts SET is_virtual = 1 WHERE full_code = 'Q~G'`); err != nil {
		t.Fatal(err)
	}
	del := env.accountID("Q~D")
	env.post(env.newBatch(accLine(del, 10), env.line(cCash, -10)))
	tgt := func(keys ...string) [][2]string {
		res := make([][2]string, len(keys))
		for i, k := range keys {
			res[i] = [2]string{ledger.FieldAccountTarget, k}
		}
		return res
	}
	for _, tt := range []struct {
		name   string
		target ledger.AccountID
		want   [][2]string
	}{
		{"required", 0, tgt(ledger.KeyAccountDeleteTargetRequired)},
		{"unknown", 99999, tgt(ledger.KeyAccountDeleteTargetUnknown)},
		{"self", del, tgt(ledger.KeyAccountDeleteTargetSubtree)},
		{"descendant", env.accountID("Q~D~A"), tgt(ledger.KeyAccountDeleteTargetSubtree)},
		{"other kind", env.accountID("QL"), tgt(ledger.KeyAccountDeleteTargetKind)},
		{"other currency", env.accountID("QE"), tgt(ledger.KeyAccountDeleteTargetCurrency)},
		{"virtual", env.accountID("Q~G"), tgt(ledger.KeyAccountDeleteTargetNotPostable)},
		{"trading", env.accountID(cTradingOf("USD")), tgt(ledger.KeyAccountDeleteTargetKind, ledger.KeyAccountDeleteTargetNotPostable)},
		{"code taken", env.accountID("Q~T"), tgt(ledger.KeyAccountDeleteCodeDuplicate)},
	} {
		vs := env.deleteRejected(del, tt.target)
		if got := violationPairs(vs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: violations = %v, want %v", tt.name, got, tt.want)
		}
		switch tt.name {
		case "unknown":
			if vs[0].Params["id"] != "99999" {
				t.Errorf("unknown: params = %v", vs[0].Params)
			}
		case "other currency":
			if vs[0].Params["currency_id"] != "USD" {
				t.Errorf("currency: params = %v", vs[0].Params)
			}
		case "code taken":
			if vs[0].Params["full_code"] != "Q~T~A" {
				t.Errorf("code: params = %v", vs[0].Params)
			}
		}
	}
	// Только субсчета: целевой счет может быть виртуальным.
	p := env.accountID("Q~P")
	if items, needs, postable, _ := env.usage(p); !reflect.DeepEqual(items, []string{"subaccounts=1"}) || !needs || postable {
		t.Errorf("usage of a group = %v, %v, %v", items, needs, postable)
	}
	env.deleteOK(p, env.accountID("Q~G"))
	if got := env.subtreeOf("Q~G"); !reflect.DeepEqual(got, []string{ind(1, "Q~G"), ind(2, "Q~G~1")}) {
		t.Errorf("virtual target subtree = %v", got)
	}
	// Торговый счет валюты и группа торговых счетов не удаляются.
	for _, code := range []string{cTradingOf("USD"), cTrading} {
		if got := violationPairs(env.deleteRejected(env.accountID(code), env.accountID("Q~T"))); !reflect.DeepEqual(got,
			[][2]string{{"id", ledger.KeyAccountDeleteTrading}}) {
			t.Errorf("%s: violations = %v", code, got)
		}
	}
	// Без ссылок и субсчетов счет удаляется без целевого счета, заданный целевой счет не проверяется.
	leaf := env.createOK(ledger.AccountInput{Code: "QX", Name: "Free", Currency: "USD", Kind: ledger.KindAssets}).ID
	if items, needs, _, _ := env.usage(leaf); len(items) != 0 || needs {
		t.Errorf("usage of a free account = %v, %v", items, needs)
	}
	env.deleteOK(leaf, 99999)
}

// Перенос, после которого документ стал бы некорректным (одинаковые счета там, где они должны различаться), отклоняется
// с названием документа на языке БД - в обе стороны.
func TestDeleteAccountDocumentConflicts(t *testing.T) {
	env := accountEnv(t)
	item := int64(env.goods(env.createGroup("QG").ID, "QPen").ID)
	for i, d := range []struct {
		name, key string
		// locTarget - склад документа привязан к целевому счету (иначе - к удаляемому).
		locTarget bool
		// setup - запросы документа: ?1 - удаляемый счет, ?2 - целевой, ?3 - место хранения, ?4 - ТМЦ.
		setup []string
	}{
		{"account movement", "account_usage.document.account_movement", false, []string{
			`INSERT INTO account_movement_table (date_time, account_id, currency_id) VALUES (20260110100000 + 0 * ?3 * ?4, ?1, 'USD')`,
			`INSERT INTO account_movement_trans (batch_id, line_no, account_id, currency_id, amount)
			 VALUES (last_insert_rowid() + 0 * ?3 * ?4, 1, ?2, 'USD', 100)`}},
		{"purchase", "account_usage.document.purchase", true, []string{
			`INSERT INTO purch_table (date_time, location_id, account_id, currency_id) VALUES (20260110100000 + 0 * ?2, ?3, ?1, 'USD')`,
			`INSERT INTO purch_line (purch_table_id, item_id, qty, amount) VALUES (last_insert_rowid() + 0 * ?1 * ?3, ?4, 1, 100)`}},
		{"sale", "account_usage.document.sale", false, []string{
			`INSERT INTO sales_table (date_time, location_id, account_id, currency_id) VALUES (20260110100000 + 0 * ?1, ?3, ?2, 'USD')`,
			`INSERT INTO sales_line (sales_table_id, item_id, qty, amount) VALUES (last_insert_rowid() + 0 * ?2 * ?3, ?4, 1, 100)`}},
		{"invent journal", "account_usage.document.invent_journal", true, []string{
			`INSERT INTO invent_journal (date_time, invent_operation_id, to_location_id, from_account_id, from_currency_id)
			 VALUES (20260110100000 + 0 * ?2, 'income', ?3, ?1, 'USD')`,
			`INSERT INTO invent_trans (invent_journal_id, item_id, qty, amount) VALUES (last_insert_rowid() + 0 * ?1 * ?3, ?4, 1, 100)`}},
	} {
		dc, tc := fmt.Sprintf("QD%d", i), fmt.Sprintf("QT%d", i)
		env.freshAccounts(dc, tc)
		del, target := env.accountID(dc), env.accountID(tc)
		locAcc := del
		if d.locTarget {
			locAcc = target
		}
		l, lvs, err := env.svc.CreateLocation(env.ctx, ledger.LocationInput{Code: "QL" + strconv.Itoa(i), Name: "Q " + d.name,
			Account: locAcc})
		if err != nil || len(lvs) > 0 {
			t.Fatal(lvs, err)
		}
		loc := int64(l.ID)
		var docID int64
		env.inTx(func(tx *sql.Tx) {
			for j, q := range d.setup {
				res, err := tx.ExecContext(env.ctx, q, int64(del), int64(target), loc, item)
				if err != nil {
					t.Fatalf("%s: %s: %v", d.name, q, err)
				}
				if j == 0 {
					docID, _ = res.LastInsertId()
				}
			}
		})
		wantDoc := strings.ReplaceAll(i18n.T(i18n.Default, d.key), "{id}", strconv.FormatInt(docID, 10))
		for _, pair := range [][2]ledger.AccountID{{del, target}, {target, del}} {
			vs := env.deleteRejected(pair[0], pair[1])
			if len(vs) != 1 || vs[0].Field != ledger.FieldAccountTarget || vs[0].Key != ledger.KeyAccountDeleteDocumentInvalid ||
				vs[0].Params[ledger.ParamDocument] != wantDoc {
				t.Errorf("%s (%d to %d): violations = %+v, want %q", d.name, pair[0], pair[1], vs, wantDoc)
			}
		}
	}
	// Операция вклада: счет операции станет счетом вклада договора.
	var contract, deposit int64
	var currency, kind string
	if err := env.svc.DB().QueryRowContext(env.ctx, `SELECT d.contract_id, d.deposit_account_id, d.currency_id, d.kind_id
	  FROM contract_deposit d ORDER BY d.contract_id LIMIT 1`).Scan(&contract, &deposit, &currency, &kind); err != nil {
		t.Fatal(err)
	}
	other := env.createOK(ledger.AccountInput{Code: "QDEP", Name: "Other", Currency: ledger.CurrencyID(currency),
		Kind: ledger.KindID(env.queryStr(`SELECT account_kind_id FROM ledger_accounts WHERE id = ?`, deposit))}).ID
	if err := env.exec(`INSERT INTO contract_batch (contract_id, kind_id, currency_id, operation_id, date_time, account_id)
	  VALUES (?, ?, ?, 'topup', 20260110100000, ?)`, contract, kind, currency, int64(other)); err != nil {
		t.Fatal(err)
	}
	vs := env.deleteRejected(other, ledger.AccountID(deposit))
	if len(vs) != 1 || vs[0].Key != ledger.KeyAccountDeleteDocumentInvalid ||
		!strings.HasPrefix(vs[0].Params[ledger.ParamDocument], strings.ReplaceAll(i18n.T(i18n.Default,
			"account_usage.document.contract_operation"), "{id}", "")) {
		t.Errorf("contract operation: violations = %+v", vs)
	}
	// Договор кредита: счет оплаты станет счетом кредита.
	var loanContract, loan int64
	if err := env.svc.DB().QueryRowContext(env.ctx, `SELECT contract_id, loan_account_id, currency_id FROM contract_loan
	  ORDER BY contract_id LIMIT 1`).Scan(&loanContract, &loan, &currency); err != nil {
		t.Fatal(err)
	}
	pay := env.createOK(ledger.AccountInput{Code: "QPAY", Name: "Pay", Currency: ledger.CurrencyID(currency),
		Kind: ledger.KindID(env.queryStr(`SELECT account_kind_id FROM ledger_accounts WHERE id = ?`, loan))}).ID
	if err := env.exec(`UPDATE contract_loan SET payment_account_id = ? WHERE contract_id = ?`, int64(pay), loanContract); err != nil {
		t.Fatal(err)
	}
	vs = env.deleteRejected(pay, ledger.AccountID(loan))
	if len(vs) != 1 || vs[0].Key != ledger.KeyAccountDeleteDocumentInvalid ||
		vs[0].Params[ledger.ParamDocument] != strings.ReplaceAll(i18n.T(i18n.Default, "account_usage.document.contract"), "{id}",
			strconv.FormatInt(loanContract, 10)) {
		t.Errorf("loan contract: violations = %+v", vs)
	}
}

// Закрытый период: предупреждение о проводках самого счета (не субсчетов) не позже границы последнего закрытия; перенос проводок
// (в том числе операции закрытия - автоматической) и ссылки настроек закрытия на целевой счет.
func TestDeleteAccountClosedPeriod(t *testing.T) {
	e := newPCEnv(t)
	e.october()
	e.closeOK(e.pcIn())
	last, ok, err := readLastClose(e.ctx, e.svc.DB())
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	closed := e.queryInt(`SELECT count(*) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  WHERE t.ledger_account_id = ? AND b.date_time <= ?`, int64(e.salary), last.Boundary)
	if closed < 3 {
		t.Fatalf("closed period lines of salary = %d", closed)
	}
	format := e.queryStr(`SELECT date_format FROM settings`)
	_, needs, _, warnings := e.usage(e.salary)
	if !needs || !reflect.DeepEqual(warnings, []ledger.Violation{ledger.AccountDeleteClosedPeriod(20261031, format, closed)}) {
		t.Errorf("warnings = %+v", warnings)
	}
	// Проводки субсчетов не переносятся и не учитываются: у группы доходов без своих проводок предупреждения нет.
	group := e.accountID("4")
	if n := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(group)); n != 0 {
		t.Fatalf("group lines = %d", n)
	}
	if _, needs, _, warnings := e.usage(group); !needs || len(warnings) != 0 {
		t.Errorf("group: needs target = %v, warnings = %+v, want none", needs, warnings)
	}
	salaryLines := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(e.salary))
	interestLines := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(e.interest))
	e.deleteOK(e.salary, e.interest)
	if got := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(e.interest)); got != salaryLines+interestLines {
		t.Errorf("interest lines = %d, want %d", got, salaryLines+interestLines)
	}
	if e.queryInt(`SELECT count(*) FROM period_close`) != 1 {
		t.Error("the period close is lost")
	}
	// Счет итога доходов (с субсчетами валют и проводками операции закрытия) переносится на другой счет капитала.
	equity := e.mkAccount("3", "9", "USD")
	total := e.usdIncome
	totalChildren := e.queryStr(`SELECT group_concat(c.code, ',') FROM ledger_accounts p JOIN ledger_accounts c ON c.lft > p.lft
	  AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = ? ORDER BY c.lft`, int64(total))
	e.deleteOK(total, equity)
	if got := e.setting(); !strings.HasPrefix(got, itoa(int64(equity))+":") {
		t.Errorf("period close setting = %q", got)
	}
	if got := e.queryStr(`SELECT ifnull(group_concat(c.code, ','), '') FROM ledger_accounts p JOIN ledger_accounts c
	  ON c.lft > p.lft AND c.rgt < p.rgt AND c.level = p.level + 1 WHERE p.id = ? ORDER BY c.lft`, int64(equity)); got != totalChildren {
		t.Errorf("equity children = %q, want %q", got, totalChildren)
	}
	// Субсчет валюты с проводками автоматической операции закрытия.
	auto := ledger.AccountID(e.queryInt(`SELECT min(t.ledger_account_id) FROM ledger_trans t JOIN ledger_batch b ON b.id = t.ledger_batch_id
	  JOIN ledger_operation o ON o.id = b.ledger_operation_id JOIN ledger_accounts a ON a.id = t.ledger_account_id
	  WHERE o.is_auto = 1 AND a.account_kind_id = 'equity'`))
	if auto == 0 {
		t.Fatal("no closing lines on an equity account")
	}
	autoLines := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(auto))
	other := e.createOK(ledger.AccountInput{Code: "QEQ", Name: "Other equity", Kind: ledger.KindEquity,
		Currency: ledger.CurrencyID(e.queryStr(`SELECT currency_id FROM ledger_accounts WHERE id = ?`, int64(auto)))}).ID
	e.deleteOK(auto, other)
	if got := e.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = ?`, int64(other)); got != autoLines {
		t.Errorf("moved closing lines = %d, want %d", got, autoLines)
	}
	// Отмена закрытия после переноса работает.
	if vs, err := e.svc.ReopenLastPeriod(e.ctx); err != nil || len(vs) > 0 {
		t.Errorf("reopen: %+v, %v", vs, err)
	}
}

// Переводы новых ключей есть во всех языках и содержат свои параметры.
func TestAccountDeleteTexts(t *testing.T) {
	keys := map[string][]string{
		ledger.KeyAccountDeleteTargetRequired: nil, ledger.KeyAccountDeleteTargetUnknown: {"{id}"},
		ledger.KeyAccountDeleteTargetKind: nil, ledger.KeyAccountDeleteTargetCurrency: {"{currency_id}"},
		ledger.KeyAccountDeleteTargetSubtree: nil, ledger.KeyAccountDeleteTargetNotPostable: nil,
		ledger.KeyAccountDeleteCodeDuplicate: {"{full_code}"}, ledger.KeyAccountDeleteDocumentInvalid: {"{document}"},
		ledger.KeyAccountDeleteTrading: nil, ledger.KeyAccountDeleteClosedPeriod: {"{date}", "{count}"},
	}
	for _, k := range ledger.UsageOrder {
		keys[k] = nil
	}
	for _, c := range accountPairConflicts {
		keys[c.docKey] = []string{"{id}"}
	}
	for _, lang := range i18n.Languages() {
		for key, params := range keys {
			got := i18n.T(lang, key)
			if got == key {
				t.Errorf("%s: no translation for %s", lang, key)
			}
			for _, p := range params {
				if !strings.Contains(got, p) {
					t.Errorf("%s %s = %q, want %s", lang, key, got, p)
				}
			}
		}
	}
}

// Миграция 27 на БД с данными: данные сохраняются; защита проведенной операции остается, при обходе меняется только
// счет строки; Down возвращает прежние триггеры, повторный Up проходит.
func TestMigration27OnExistingData(t *testing.T) {
	env := newTestEnv(t)
	path := env.path("old.ledgerit")
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	p, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA application_id = "+itoa(ApplicationID))
	if _, err = p.UpTo(env.ctx, 26); err != nil {
		t.Fatal(err)
	}
	mustExecDB(t, env, db, "PRAGMA user_version = 26")
	mustExecDB(t, env, db, `INSERT INTO currency (id, symbol, name, denom) VALUES ('USD', '$', 'US Dollar', 100)`)
	mustExecDB(t, env, db, `INSERT INTO settings (id, created_at, title, default_currency_id, language, code_separator,
	  date_format, time_format, decimal_separator) VALUES (1, 20260101000000, 'Home', 'USD', 'en_US', ':', 'YYYY.MM.DD',
	  'hh:mm:ss', ',')`)
	mustExecDB(t, env, db, `INSERT INTO account_kind (id, name, sort_order) VALUES ('assets', 'Assets', 10), ('income', 'Income', 40)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_operation (id, label, sort_order) VALUES ('general', 'General', 100)`)
	mustExecDB(t, env, db, `INSERT INTO ledger_accounts (id, lft, rgt, level, code, full_code, name, currency_id, balance,
	  account_kind_id) VALUES (1, 1, 2, 0, 'A', 'A', 'Cash', 'USD', 500, 'assets'), (2, 3, 4, 0, 'I', 'I', 'Income', 'USD', -500, 'income'),
	  (3, 5, 6, 0, 'B', 'B', 'Bank', 'USD', 0, 'assets')`)
	mustExecDB(t, env, db, `INSERT INTO ledger_batch (id, date_time, notes, ledger_operation_id) VALUES (1, 20260105100000, 'x', 'general')`)
	mustExecDB(t, env, db, `INSERT INTO ledger_trans (ledger_batch_id, ledger_account_id, amount, currency_id)
	  VALUES (1, 1, 500, 'USD'), (1, 2, -500, 'USD')`)
	mustExecDB(t, env, db, `UPDATE ledger_batch SET posted = 1 WHERE id = 1`)
	triggers := `SELECT group_concat(name || '=' || sql, ';') FROM (SELECT * FROM sqlite_master WHERE type = 'trigger' ORDER BY name)`
	dump := `SELECT (SELECT group_concat(id || '/' || full_code || '/' || balance, ';') FROM ledger_accounts) || '|' ||
	  (SELECT group_concat(id || '/' || posted, ';') FROM ledger_batch) || '|' ||
	  (SELECT group_concat(ledger_account_id || '/' || amount || '/' || note, ';') FROM ledger_trans)`
	var before, triggersBefore string
	if err = db.QueryRowContext(env.ctx, dump).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(env.ctx, triggers).Scan(&triggersBefore); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}

	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatalf("open: %v", err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(dump); got != before {
		t.Errorf("data after migration = %q, want %q", got, before)
	}
	for name, q := range map[string]string{
		"account without bypass": `UPDATE ledger_trans SET ledger_account_id = 3 WHERE ledger_account_id = 1`,
		"note without bypass":    `UPDATE ledger_trans SET note = 'n' WHERE ledger_account_id = 1`,
	} {
		if err = env.exec(q); err == nil || !strings.Contains(err.Error(), "posted batch") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	env.inTx(func(tx *sql.Tx) {
		if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_auto_bypass (id) VALUES (1)`); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(env.ctx, `UPDATE ledger_trans SET note = 'n', ledger_account_id = 3 WHERE ledger_account_id = 1`); err == nil ||
			!strings.Contains(err.Error(), "posted batch") {
			t.Errorf("note with bypass: err = %v", err)
		}
		if _, err = tx.ExecContext(env.ctx, `UPDATE ledger_trans SET ledger_account_id = 3 WHERE ledger_account_id = 1`); err != nil {
			t.Errorf("account with bypass: %v", err)
		}
		if _, err = tx.ExecContext(env.ctx, `DELETE FROM ledger_auto_bypass`); err != nil {
			t.Fatal(err)
		}
	})
	if got := env.queryInt(`SELECT count(*) FROM ledger_trans WHERE ledger_account_id = 3`); got != 1 {
		t.Errorf("moved lines = %d", got)
	}
	if err = env.svc.Close(); err != nil {
		t.Fatal(err)
	}

	if db, err = openSQL(env.ctx, string(path)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if p, err = newProvider(db); err != nil {
		t.Fatal(err)
	}
	if _, err = p.DownTo(env.ctx, 26); err != nil {
		t.Fatal(err)
	}
	var after string
	if err = db.QueryRowContext(env.ctx, triggers).Scan(&after); err != nil || after != triggersBefore {
		t.Errorf("triggers after Down differ from version 26: %v", err)
	}
	if _, err = p.UpTo(env.ctx, 27); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// Переполнение при сложении остатка счета - ошибка, БД не меняется. Складские остатки при переносе не складываются:
// склады переходят на целевой счет целиком.
func TestDeleteAccountOverflow(t *testing.T) {
	env := accountEnv(t)
	for _, tt := range []struct {
		name      string
		balance   int64
		toBalance int64
		want      error
	}{
		{"balance", 1, math.MaxInt64, ledger.ErrAmountOverflow},
		{"negative balance", -1, math.MinInt64, ledger.ErrAmountOverflow},
	} {
		code := strings.ReplaceAll(tt.name, " ", "_")
		env.freshAccounts("QO_"+code, "QO_"+code+"~D", "QO_"+code+"~T")
		del, target := env.accountID("QO_"+code+"~D"), env.accountID("QO_"+code+"~T")
		env.newBatch(accLine(del, 1), env.line(cCash, -1)) // черновая проводка: счет требует переноса
		if err := env.exec(`UPDATE ledger_accounts SET balance = CASE id WHEN ? THEN ? ELSE ? END WHERE id IN (?, ?)`,
			int64(del), tt.balance, tt.toBalance, int64(del), int64(target)); err != nil {
			t.Fatal(err)
		}
		before := env.fullDump()
		vs, err := env.svc.DeleteAccount(env.ctx, del, target)
		if !errors.Is(err, tt.want) || len(vs) != 0 {
			t.Errorf("%s: violations = %+v, err = %v, want %v", tt.name, vs, err, tt.want)
		}
		if env.fullDump() != before {
			t.Errorf("%s: the database changed after a failed delete", tt.name)
		}
	}
}
