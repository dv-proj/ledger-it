package database

import (
	"database/sql"
	"fmt"
	"sync"
	"testing"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// cacheConn возвращает обертку соединения открытой БД сервиса.
func (e *testEnv) cacheConn() *cachingConn {
	e.t.Helper()
	conn, err := e.svc.DB().Conn(e.ctx)
	if err != nil {
		e.t.Fatalf("get connection: %v", err)
	}
	defer func() { _ = conn.Close() }()
	var cc *cachingConn
	if err = conn.Raw(func(dc any) error {
		cc = dc.(*cachingConn)
		return nil
	}); err != nil {
		e.t.Fatalf("raw connection: %v", err)
	}
	return cc
}

// cached сообщает, есть ли запрос q в кэше соединения cc, и размер кэша.
func cached(cc *cachingConn, q string) (bool, int) {
	cc.mu.Lock()
	defer cc.mu.Unlock()
	_, ok := cc.items[q]
	return ok, len(cc.items)
}

// queryInts выполняет запрос q через q и возвращает целые первого столбца.
func queryInts(t *testing.T, e *testEnv, q rowsQueryer, query string, args ...any) []int64 {
	t.Helper()
	var res []int64
	if err := scanRows(e.ctx, q, query, args, func(scan func(...any) error) error {
		var v int64
		if err := scan(&v); err != nil {
			return err
		}
		res = append(res, v)
		return nil
	}); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return res
}

const seriesQuery = `WITH RECURSIVE s(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM s WHERE n < ?) SELECT n * ? FROM s`

func TestStmtCacheReusesAndClosesWithDatabase(t *testing.T) {
	e := newTestEnv(t)
	path := e.createPlain("d.ledgerit", e.params(), Options{})
	const q = `SELECT count(*) FROM settings WHERE id = ?`
	db := e.svc.DB()
	for range 3 {
		var n int
		if err := db.QueryRowContext(e.ctx, q, 1).Scan(&n); err != nil || n != 1 {
			t.Fatalf("count = %d, err = %v", n, err)
		}
	}
	cc := e.cacheConn()
	if ok, _ := cached(cc, q); !ok {
		t.Fatal("query is not cached after use")
	}

	if err := e.svc.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, size := cached(cc, q); size != 0 {
		t.Fatalf("cache size after close = %d, want 0", size)
	}

	if err := e.svc.Open(e.ctx, path, Options{}); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	cc2 := e.cacheConn()
	if cc2 == cc {
		t.Fatal("reopened database reuses the closed connection")
	}
	if ok, _ := cached(cc2, q); ok {
		t.Fatal("reopened database starts with a non-empty cache")
	}
}

func TestStmtCacheDisabledBeforeEnable(t *testing.T) {
	e := newTestEnv(t)
	path := e.createPlain("d.ledgerit", e.params(), Options{})
	_ = e.svc.Close()
	db, err := openSQL(e.ctx, string(path))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	const q = `SELECT id FROM settings WHERE id = ?`
	if got := queryInts(t, e, db, q, 1); len(got) != 1 {
		t.Fatalf("rows = %v", got)
	}
	conn, err := db.Conn(e.ctx)
	if err != nil {
		t.Fatalf("connection: %v", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.Raw(func(dc any) error {
		if _, size := cached(dc.(*cachingConn), q); size != 0 {
			t.Errorf("cache size without enable = %d, want 0", size)
		}
		return nil
	})
}

// Тот же запрос внутри чтения его строк готовится отдельно: общий sqlite3_stmt не сбрасывается.
func TestStmtCacheNestedSameQueryInTx(t *testing.T) {
	e := newTestEnv(t)
	e.createPlain("d.ledgerit", e.params(), Options{})
	var outer, inner []int64
	vs, err := inTxVs(e.ctx, e.svc, "nested", func(tx *sql.Tx) ([]ledger.Violation, error) {
		inner = queryInts(t, e, tx, seriesQuery, 2, 100) // запрос попадает в кэш
		inner = nil
		err := scanRows(e.ctx, tx, seriesQuery, []any{5, 1}, func(scan func(...any) error) error {
			var v int64
			if err := scan(&v); err != nil {
				return err
			}
			outer = append(outer, v)
			inner = append(inner, queryInts(t, e, tx, seriesQuery, 2, 100)...)
			return nil
		})
		return nil, err
	})
	if err != nil || len(vs) > 0 {
		t.Fatalf("err = %v, violations = %v", err, vs)
	}
	if fmt.Sprint(outer) != "[1 2 3 4 5]" {
		t.Errorf("outer rows = %v, want [1 2 3 4 5]", outer)
	}
	if len(inner) != 10 || inner[0] != 100 || inner[1] != 200 {
		t.Errorf("inner rows = %v, want 5 x [100 200]", inner)
	}
}

// Кэш ограничен stmtCacheSize; вытесненный во время чтения запрос дочитывается и закрывается после.
func TestStmtCacheEvictionBounded(t *testing.T) {
	e := newTestEnv(t)
	e.createPlain("d.ledgerit", e.params(), Options{})
	db := e.svc.DB()
	vs, err := inTxVs(e.ctx, e.svc, "evict", func(tx *sql.Tx) ([]ledger.Violation, error) {
		busy, err := tx.QueryContext(e.ctx, seriesQuery, 3, 10)
		if err != nil {
			return nil, err
		}
		defer func() { _ = busy.Close() }()
		if !busy.Next() {
			return nil, busy.Err()
		}
		for i := range stmtCacheSize + 10 {
			var v int
			if err = tx.QueryRowContext(e.ctx, fmt.Sprintf(`SELECT %d + ?`, i), 1).Scan(&v); err != nil || v != i+1 {
				return nil, fmt.Errorf("query %d: v = %d, err = %w", i, v, err)
			}
		}
		var rest []int64
		for {
			var v int64
			if err = busy.Scan(&v); err != nil {
				return nil, err
			}
			rest = append(rest, v)
			if !busy.Next() {
				break
			}
		}
		if fmt.Sprint(rest) != "[10 20 30]" {
			return nil, fmt.Errorf("evicted busy rows = %v, want [10 20 30]", rest)
		}
		return nil, busy.Err()
	})
	if err != nil || len(vs) > 0 {
		t.Fatalf("err = %v, violations = %v", err, vs)
	}
	cc := e.cacheConn()
	if ok, size := cached(cc, seriesQuery); ok || size > stmtCacheSize {
		t.Fatalf("series cached = %v, size = %d, want evicted and size <= %d", ok, size, stmtCacheSize)
	}
	if got := queryInts(t, e, db, seriesQuery, 2, 7); fmt.Sprint(got) != "[7 14]" {
		t.Fatalf("rows after eviction = %v", got)
	}
}

func TestStmtCacheConcurrent(t *testing.T) {
	e := newTestEnv(t)
	e.createPlain("d.ledgerit", e.params(), Options{})
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for g := range 8 {
		wg.Go(func() {
			for i := range 50 {
				want := int64(g*1000 + i)
				if g%2 == 0 {
					var v int64
					if err := e.svc.DB().QueryRowContext(e.ctx, `SELECT ? + 0`, want).Scan(&v); err != nil || v != want {
						errs <- fmt.Errorf("db: v = %d, want %d, err = %w", v, want, err)
						return
					}
					continue
				}
				if _, err := inTxVs(e.ctx, e.svc, "concurrent", func(tx *sql.Tx) ([]ledger.Violation, error) {
					var v int64
					if err := tx.QueryRowContext(e.ctx, `SELECT ? + 0`, want).Scan(&v); err != nil || v != want {
						return nil, fmt.Errorf("tx: v = %d, want %d, err = %w", v, want, err)
					}
					return nil, nil
				}); err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}
