package database

import (
	"errors"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// assertBalancesRecounted проверяет, что остатки счетов совпадают с пересчетом по проведенной истории.
func (e *testEnv) assertBalancesRecounted(step string) {
	e.t.Helper()
	if r := e.recountBalances(ledger.RecountCheck); len(r.Diffs) != 0 {
		e.t.Fatalf("%s: balances differ from the posted history: %v", step, balanceDiffs(r))
	}
	if n := e.queryInt(`SELECT count(*) FROM ledger_balance_bypass`); n != 0 {
		e.t.Fatalf("%s: balance bypass rows left = %d", step, n)
	}
}

// Остатки ведут триггеры: после случайных проведений, снятий проведения и объединения счетов (перенос проведенных
// проводок) остатки совпадают с пересчетом по проведенной истории.
func TestBalanceTriggersFollowPostedHistory(t *testing.T) {
	env := accountEnv(t)
	env.assertBalancesRecounted("test data")
	env.freshAccounts("BT", "BT~A", "BT~B", "BT~C")
	codes := []string{cCash, cChecking, cSavings, cFood, "BT~A", "BT~B", "BT~C"}
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // воспроизводимая последовательность теста
	var posted, drafts []ledger.BatchID
	for i := range 60 {
		step := "step " + strconv.Itoa(i)
		switch op := rnd.IntN(4); {
		case op == 0 && len(posted) > 0:
			k := rnd.IntN(len(posted))
			env.unpost(posted[k])
			drafts = append(drafts, posted[k])
			posted = append(posted[:k], posted[k+1:]...)
		case op == 1 && len(drafts) > 0:
			k := rnd.IntN(len(drafts))
			env.post(drafts[k])
			posted = append(posted, drafts[k])
			drafts = append(drafts[:k], drafts[k+1:]...)
		default:
			// Несколько строк, в том числе по одному счету дважды; сумма операции нулевая.
			n := 2 + rnd.IntN(3)
			lines := make([]ledger.BatchLineInput, 0, n+1)
			var total ledger.Amount
			for range n {
				a := ledger.Amount(rnd.IntN(20001) - 10000)
				total += a
				lines = append(lines, env.line(codes[rnd.IntN(len(codes))], a))
			}
			lines = append(lines, env.line(codes[rnd.IntN(len(codes))], -total))
			id := env.newBatch(lines...)
			if rnd.IntN(3) > 0 {
				env.post(id)
				posted = append(posted, id)
			} else {
				drafts = append(drafts, id)
			}
		}
		env.assertBalancesRecounted(step)
	}
	if env.balance("BT~A") == 0 || env.balance("BT~B") == 0 {
		t.Fatal("random history left the merged accounts without balances")
	}
	// Объединение: проведенные и черновые проводки BT~A переходят на BT~B вместе с остатком.
	sum := env.balance("BT~A") + env.balance("BT~B")
	vs, err := env.svc.DeleteAccount(env.ctx, env.accountID("BT~A"), env.accountID("BT~B"))
	if err != nil || len(vs) > 0 {
		t.Fatalf("merge accounts: violations = %+v, err = %v", vs, err)
	}
	if got := env.balance("BT~B"); got != sum {
		t.Errorf("merged balance = %d, want %d", got, sum)
	}
	env.assertBalancesRecounted("merge")
	for _, id := range posted {
		env.unpost(id)
	}
	env.assertBalancesRecounted("unpost all")
	if got := env.queryInt(`SELECT count(*) FROM ledger_accounts WHERE full_code LIKE 'BT~%' AND balance <> 0`); got != 0 {
		t.Errorf("accounts with a balance after unposting everything = %d", got)
	}
}

// Прямая правка остатка отклоняется с id счета; обход для кода работает только внутри транзакции.
func TestBalanceDirectUpdateRejected(t *testing.T) {
	env := accountEnv(t)
	cash := env.accountID(cCash)
	before := env.balance(cCash)
	err := env.exec(`UPDATE ledger_accounts SET balance = balance + 1 WHERE id = ?`, int64(cash))
	if want := "cannot change the balance of account " + strconv.FormatInt(int64(cash), 10); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if env.balance(cCash) != before {
		t.Fatal("balance changed")
	}
	if err = env.execBalance(`UPDATE ledger_accounts SET balance = balance + 1 WHERE id = ?`, int64(cash)); err != nil {
		t.Fatalf("update under the bypass: %v", err)
	}
	if env.balance(cCash) != before+1 {
		t.Fatal("balance not changed under the bypass")
	}
	// Строка обхода, оставленная в транзакции, не дает ее зафиксировать.
	tx, err := env.svc.DB().BeginTx(env.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(env.ctx, `INSERT INTO ledger_balance_bypass (id) VALUES ('manual')`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err == nil {
		t.Fatal("commit with a left balance bypass row must fail")
	}
}

// Переполнение остатка при проведении и снятии проведения - ledger.ErrAmountOverflow с id счета; ничего не меняется.
func TestBalanceOverflow(t *testing.T) {
	env := accountEnv(t)
	cash := env.accountID(cCash)
	id := env.newBatch(env.line(cCash, 5), env.line(cChecking, -5))
	check := func(name string, act func() ([]ledger.Violation, error)) {
		t.Helper()
		before := env.dump()
		vs, err := act()
		if !errors.Is(err, ledger.ErrAmountOverflow) || len(vs) != 0 {
			t.Fatalf("%s: violations = %v, err = %v, want an overflow", name, vs, err)
		}
		if want := "account balance overflow: account " + strconv.FormatInt(int64(cash), 10); !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
		if env.dump() != before {
			t.Errorf("%s: database changed", name)
		}
	}
	if err := env.execBalance(`UPDATE ledger_accounts SET balance = ? WHERE id = ?`, int64(math.MaxInt64-4), int64(cash)); err != nil {
		t.Fatal(err)
	}
	check("post", func() ([]ledger.Violation, error) {
		_, vs, err := env.svc.PostBatch(env.ctx, id)
		return vs, err
	})
	if err := env.execBalance(`UPDATE ledger_accounts SET balance = 0 WHERE id = ?`, int64(cash)); err != nil {
		t.Fatal(err)
	}
	env.post(id)
	if err := env.execBalance(`UPDATE ledger_accounts SET balance = ? WHERE id = ?`, int64(math.MinInt64+4), int64(cash)); err != nil {
		t.Fatal(err)
	}
	check("unpost", func() ([]ledger.Violation, error) {
		_, vs, err := env.svc.UnpostBatch(env.ctx, id)
		return vs, err
	})
}

// Миграция 41 на БД версии 40 с проведенными данными: остатки не меняются, после нее остатки ведут триггеры.
func TestMigrationBalanceTriggers(t *testing.T) {
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	path := env.create("m41.ledgerit", p, Options{})
	const balancesQ = `SELECT group_concat(id || ':' || balance, ',') FROM (SELECT id, balance FROM ledger_accounts ORDER BY id)`
	if env.queryInt(`SELECT count(*) FROM ledger_batch WHERE posted = 1`) == 0 {
		t.Fatal("test data has no posted batches")
	}
	balances := env.queryStr(balancesQ)
	if err := env.svc.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := openSQL(env.ctx, string(path))
	if err != nil {
		t.Fatal(err)
	}
	prov, err := newProvider(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prov.DownTo(env.ctx, 40); err != nil {
		t.Fatal(err)
	}
	if queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name LIKE '%balance%' AND type IN ('table', 'trigger')`) != 0 {
		t.Fatal("balance triggers are left after Down")
	}
	// Без триггеров остаток правится напрямую (как прежде код приложения): портим и восстанавливаем.
	mustExecDB(t, env, db, `UPDATE ledger_accounts SET balance = balance + 1`)
	mustExecDB(t, env, db, `UPDATE ledger_accounts SET balance = balance - 1`)
	mustExecDB(t, env, db, "PRAGMA user_version = 40")
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = env.svc.Open(env.ctx, path, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := env.queryInt("PRAGMA user_version"); got != latestSchemaVersion {
		t.Errorf("user_version = %d", got)
	}
	if got := env.queryStr(balancesQ); got != balances {
		t.Errorf("balances = %s, want %s", got, balances)
	}
	if err = env.exec(`UPDATE ledger_accounts SET balance = balance + 1`); err == nil {
		t.Error("direct balance update must fail after the migration")
	}
	before := env.balance(cCash)
	env.post(env.newBatch(env.line(cCash, 7), env.line(cChecking, -7)))
	if got := env.balance(cCash); got != before+7 {
		t.Errorf("cash balance = %d, want %d", got, before+7)
	}
}

// После отказа проведения (переполнение) строка обхода не остается и защита остатка действует.
func TestBalanceBypassNotLeftAfterFailure(t *testing.T) {
	env := accountEnv(t)
	cash := env.accountID(cCash)
	if err := env.execBalance(`UPDATE ledger_accounts SET balance = ? WHERE id = ?`, int64(math.MaxInt64), int64(cash)); err != nil {
		t.Fatal(err)
	}
	id := env.newBatch(env.line(cCash, 1), env.line(cChecking, -1))
	if _, _, err := env.svc.PostBatch(env.ctx, id); !errors.Is(err, ledger.ErrAmountOverflow) {
		t.Fatalf("err = %v, want an overflow", err)
	}
	if n := env.queryInt(`SELECT count(*) FROM ledger_balance_bypass`); n != 0 {
		t.Fatalf("bypass rows = %d", n)
	}
	err := env.exec(`UPDATE ledger_accounts SET balance = 0 WHERE id = ?`, int64(cash))
	if err == nil {
		t.Fatal("direct update must fail after a failed posting")
	}
}
