package database

import (
	"container/list"
	"context"
	"database/sql/driver"
	"errors"
	"sync"
	"sync/atomic"
)

// Кэш подготовленных запросов. modernc.org/sqlite держит скомпилированный sqlite3_stmt в подготовленном запросе
// (driver.Stmt) из одного оператора, но разовые Exec/Query соединения готовят запрос заново и сразу его закрывают:
// без повторного использования большая часть времени уходит на компиляцию SQL. Подготовленный запрос принадлежит
// соединению, поэтому кэш живет в обертке соединения драйвера (cachingConn): он прозрачен для всех вызовов
// db.*Context и tx.*Context, в том числе внутри транзакции (соединение у БД одно, SetMaxOpenConns(1), и подготовка
// на *sql.DB внутри транзакции ждала бы его вечно), и закрывается вместе с соединением - при закрытии *sql.DB (Close
// сервиса, открытие или создание другой БД). Кэш включается только после миграций и начальной настройки
// (stmtCacheSwitch.enable): до этого соединение работает как драйвер без обертки.
//
// Запрос с соединением таблиц (JOIN) и условием «столбец = ?» SQLite помечает как зависящий от значения параметра
// и после каждой новой привязки компилирует заново - кэш ему не помогает. Унарный плюс (`d.id = +?`) снимает пометку,
// не меняя ни результата, ни плана (параметр без родства, как и без плюса); так записаны горячие запросы (чтение
// документа по id, проводки операции, счета разноски, фильтр списка договоров).

// stmtCacheSize - наибольшее число запросов в кэше одного соединения. Статических запросов в пакете несколько сотен;
// запросы с переменным числом параметров (IN-списки) дают новые ключи, поэтому кэш ограничен и вытесняет давно не
// использованные запросы.
const stmtCacheSize = 512

// stmtCacheSwitch включает кэш подготовленных запросов у всех соединений одной *sql.DB.
type stmtCacheSwitch struct {
	on atomic.Bool
}

// enable включает кэш; до вызова запросы выполняются драйвером напрямую, без кэша.
func (w *stmtCacheSwitch) enable() { w.on.Store(true) }

// cachingConnector оборачивает соединения драйвера в cachingConn.
type cachingConnector struct {
	driver.Connector
	sw *stmtCacheSwitch
}

// sqliteConn - возможности соединения modernc.org/sqlite, которые использует database/sql.
type sqliteConn interface {
	driver.Conn
	driver.ConnPrepareContext
	driver.ConnBeginTx
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

// sqliteStmt - возможности подготовленного запроса modernc.org/sqlite.
type sqliteStmt interface {
	driver.Stmt
	driver.StmtExecContext
	driver.StmtQueryContext
}

// Connect открывает соединение драйвера и оборачивает его кэшем.
func (c cachingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	sc, ok := conn.(sqliteConn)
	if !ok {
		_ = conn.Close()
		return nil, errors.New("sqlite driver connection lacks required interfaces")
	}
	return &cachingConn{conn: sc, sw: c.sw, items: make(map[string]*list.Element), lru: list.New()}, nil
}

// cachingConn - соединение драйвера с кэшем подготовленных запросов по тексту SQL. database/sql не использует
// соединение из нескольких горутин одновременно; mu страхует кэш на случай закрытия запроса и соединения из разных
// горутин.
type cachingConn struct {
	conn sqliteConn
	sw   *stmtCacheSwitch

	mu    sync.Mutex
	items map[string]*list.Element // значение элемента - *cachedEntry
	lru   *list.List               // спереди - недавно использованные
}

// cachedEntry - подготовленный запрос в кэше. busy - запрос выдан и еще не закрыт (например, открыты его строки):
// тот же запрос во время использования готовится заново без кэша, потому что одновременное выполнение сбросило бы
// общий sqlite3_stmt. evicted - запрос вытеснен из кэша, пока был занят: закрывается при освобождении.
type cachedEntry struct {
	query   string
	stmt    sqliteStmt
	busy    bool
	evicted bool
}

// entryOf возвращает запрос элемента списка lru (в списке только *cachedEntry).
func entryOf(el *list.Element) *cachedEntry {
	e, _ := el.Value.(*cachedEntry)
	return e
}

// Prepare готовит запрос (через кэш, если он включен).
func (c *cachingConn) Prepare(query string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), query)
}

// PrepareContext возвращает подготовленный запрос из кэша или готовит новый и кладет его в кэш. Закрытие
// возвращенного запроса освобождает его для повторного использования, а не закрывает.
func (c *cachingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	if !c.sw.on.Load() {
		return c.conn.PrepareContext(ctx, query)
	}
	c.mu.Lock()
	if el, ok := c.items[query]; ok {
		e := entryOf(el)
		if !e.busy {
			e.busy = true
			c.lru.MoveToFront(el)
			c.mu.Unlock()
			return &cachedStmt{c: c, e: e}, nil
		}
		c.mu.Unlock()
		return c.conn.PrepareContext(ctx, query) // запрос занят: разовая подготовка
	}
	c.mu.Unlock()

	ds, err := c.conn.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	st, ok := ds.(sqliteStmt)
	if !ok {
		return ds, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, dup := c.items[query]; dup {
		return ds, nil
	}
	c.makeRoomLocked()
	e := &cachedEntry{query: query, stmt: st, busy: true}
	c.items[query] = c.lru.PushFront(e)
	return &cachedStmt{c: c, e: e}, nil
}

// makeRoomLocked освобождает место для нового запроса, вытесняя давно не использованные. Занятый вытесненный запрос
// закрывается при освобождении.
func (c *cachingConn) makeRoomLocked() {
	for c.lru.Len() >= stmtCacheSize {
		el := c.lru.Back()
		e := entryOf(el)
		c.lru.Remove(el)
		delete(c.items, e.query)
		if e.busy {
			e.evicted = true
		} else {
			_ = e.stmt.Close()
		}
	}
}

// release освобождает выданный запрос; вытесненный за время использования - закрывает.
func (c *cachingConn) release(e *cachedEntry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	e.busy = false
	if e.evicted {
		return e.stmt.Close()
	}
	return nil
}

// ExecContext без кэша передает запрос драйверу; с кэшем возвращает driver.ErrSkip, и database/sql выполняет его через
// PrepareContext (кэш) и закрывает подготовленный запрос (освобождение).
func (c *cachingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if c.sw.on.Load() {
		return nil, driver.ErrSkip
	}
	return c.conn.ExecContext(ctx, query, args)
}

// QueryContext - как ExecContext: с кэшем запрос идет через PrepareContext и освобождается при закрытии строк.
func (c *cachingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.sw.on.Load() {
		return nil, driver.ErrSkip
	}
	return c.conn.QueryContext(ctx, query, args)
}

// Close закрывает все запросы кэша и соединение.
func (c *cachingConn) Close() error {
	c.mu.Lock()
	var errs []error
	for el := c.lru.Front(); el != nil; el = el.Next() {
		if err := entryOf(el).stmt.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	c.items = make(map[string]*list.Element)
	c.lru.Init()
	c.mu.Unlock()
	return errors.Join(append(errs, c.conn.Close())...)
}

// Begin начинает транзакцию.
//
//nolint:staticcheck // driver.Conn требует Begin; database/sql вызывает BeginTx
func (c *cachingConn) Begin() (driver.Tx, error) { return c.conn.Begin() }

// BeginTx начинает транзакцию.
func (c *cachingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.conn.BeginTx(ctx, opts)
}

// Ping проверяет соединение.
func (c *cachingConn) Ping(ctx context.Context) error { return c.conn.Ping(ctx) }

// ResetSession проверяет соединение перед повторным использованием.
func (c *cachingConn) ResetSession(ctx context.Context) error { return c.conn.ResetSession(ctx) }

// IsValid сообщает, можно ли вернуть соединение в пул.
func (c *cachingConn) IsValid() bool { return c.conn.IsValid() }

// cachedStmt - выданный из кэша запрос; Close освобождает его, а не закрывает.
type cachedStmt struct {
	c      *cachingConn
	e      *cachedEntry
	closed bool
}

// Close возвращает запрос в кэш (повторный вызов ничего не делает).
func (s *cachedStmt) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.c.release(s.e)
}

// NumInput - число параметров запроса.
func (s *cachedStmt) NumInput() int { return s.e.stmt.NumInput() }

// Exec выполняет запрос без контекста.
//
//nolint:staticcheck // driver.Stmt требует Exec; database/sql вызывает ExecContext
func (s *cachedStmt) Exec(args []driver.Value) (driver.Result, error) { return s.e.stmt.Exec(args) }

// Query выполняет запрос без контекста.
//
//nolint:staticcheck // driver.Stmt требует Query; database/sql вызывает QueryContext
func (s *cachedStmt) Query(args []driver.Value) (driver.Rows, error) { return s.e.stmt.Query(args) }

// ExecContext выполняет запрос.
func (s *cachedStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	return s.e.stmt.ExecContext(ctx, args)
}

// QueryContext выполняет запрос; строки читают общий sqlite3_stmt, поэтому запрос занят до их закрытия.
func (s *cachedStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	return s.e.stmt.QueryContext(ctx, args)
}
