package demo

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/dv-proj/ledger-it/internal/platform/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/server"
)

// BuildFile создаёт тестовую БД с операциями за предыдущий месяц (относительно текущей даты).
func BuildFile(ctx context.Context, path, language string) error {
	return BuildFileAt(ctx, path, language, time.Now())
}

// BuildFileAt создаёт в path новую БД на языке language (существующий файл и -wal/-shm удаляются) и строит в ней сценарий internal/demo
// в месяце, предшествующем месяцу now. Сервер работает в процессе: запросы идут напрямую в http.Handler, сетевой порт не открывается.
func BuildFileAt(ctx context.Context, path, language string, now time.Time) (err error) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if e := os.Remove(path + suffix); e != nil && !os.IsNotExist(e) {
			return fmt.Errorf("demo: remove %s: %w", path+suffix, e)
		}
	}
	if e := os.MkdirAll(filepath.Dir(path), 0o750); e != nil {
		return fmt.Errorf("demo: %w", e)
	}
	h, closer, err := server.New(server.Config{DBPath: path, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	defer func() {
		if e := closer.Close(); e != nil && err == nil {
			err = fmt.Errorf("demo: close: %w", e)
		}
	}()
	hc := &http.Client{Transport: handlerTransport{h}}
	_, err = Build(ctx, NewClients(jsonrpc.NewClient("http://ledger.invalid/rpc", hc)), language, now)
	return err
}

// BuildDB строит сценарий в уже открытой пустой БД (например, в памяти); закрывает БД вызывающий.
func BuildDB(ctx context.Context, db *sql.DB, language string, now time.Time) error {
	h, _, err := server.New(server.Config{DB: db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	hc := &http.Client{Transport: handlerTransport{h}}
	_, err = Build(ctx, NewClients(jsonrpc.NewClient("http://ledger.invalid/rpc", hc)), language, now)
	return err
}

// handlerTransport — http.RoundTripper, вызывающий http.Handler в памяти.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &recorder{header: http.Header{}, status: http.StatusOK}
	var body io.Reader = http.NoBody
	if req.Body != nil {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		_ = req.Body.Close()
		body = bytes.NewReader(data)
	}
	r2 := req.Clone(req.Context())
	r2.Body = io.NopCloser(body)
	r2.RequestURI = req.URL.RequestURI()
	t.h.ServeHTTP(rec, r2)
	return &http.Response{Status: http.StatusText(rec.status), StatusCode: rec.status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: rec.header, Body: io.NopCloser(&rec.body), ContentLength: int64(rec.body.Len()), Request: req}, nil
}

// recorder — минимальный http.ResponseWriter, накапливающий ответ в памяти.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(code int)        { r.status = code }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }
