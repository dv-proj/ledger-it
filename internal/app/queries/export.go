package queries

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"iter"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Exporter — запрос выгрузки операций за период в файл.
type Exporter struct {
	uow     app.UnitOfWork
	clock   shared.Clock
	sink    export.Sink
	writers export.Writers
	version string
}

// NewExporter создаёт запрос: sink — приёмник файла, writers — писатели форматов, version — версия сборки.
func NewExporter(uow app.UnitOfWork, clock shared.Clock, sink export.Sink, writers export.Writers, version string) *Exporter {
	return &Exporter{uow: uow, clock: clock, sink: sink, writers: writers, version: version}
}

// ExportResult — итог выгрузки.
type ExportResult struct {
	Path         string
	Transactions int64
	BytesWritten int64 // размер итогового файла (при zip — архива)
	Info         export.Info
}

// Export выгружает операции с датой в [from, to] и справочники в файл path. Данные читаются в одной read-транзакции;
// файл пишется через Sink: Commit при успехе, Abort при любой ошибке или отмене контекста.
func (q *Exporter) Export(ctx context.Context, from, to shared.Date, format export.Format, path string, zip bool) (ExportResult, error) {
	if err := q.validate(from, to, format, path, zip); err != nil {
		return ExportResult{}, err
	}
	writer, _ := q.writers.Writer(format) // наличие проверено в validate
	f, err := q.sink.Create(path)
	if err != nil {
		if errors.Is(err, export.ErrDirMissing) {
			return ExportResult{}, shared.Validation("path", "directory does not exist").Reason("DIR_MISSING")
		}
		return ExportResult{}, shared.ExportWriteFailed(err)
	}
	committed := false
	defer func() {
		if !committed {
			f.Abort()
		}
	}()

	res := ExportResult{Path: path}
	out := &countWriter{w: f}
	err = q.uow.View(ctx, func(ctx context.Context, r app.Repositories) (err error) {
		if _, err = app.RequireInit(ctx, r); err != nil {
			return err
		}
		src := r.ExportSource(from, to)
		info, err := src.Info(ctx)
		if err != nil {
			return err
		}
		info.AppVersion, info.ExportedAt = q.version, q.clock.Now()
		res.Info = info
		cs := &countSource{Source: src, info: info}
		if err = writeResult(ctx, writer, out, cs, format, path, zip, info.ExportedAt); err != nil {
			return err
		}
		res.Transactions = cs.n
		return nil
	})
	if err != nil {
		return ExportResult{}, err
	}
	if err = ctx.Err(); err != nil { // отмена после записи: результат не публикуется
		return ExportResult{}, err
	}
	if err = f.Commit(); err != nil {
		return ExportResult{}, shared.ExportWriteFailed(err)
	}
	committed = true
	res.BytesWritten = out.n
	return res, nil
}

// validate проверяет диапазон, формат (в том числе наличие писателя) и путь; БД и файлы не трогает.
func (q *Exporter) validate(from, to shared.Date, format export.Format, path string, zip bool) error {
	if from == 0 {
		return shared.Validation("date_from", "date_from is required").Reason("REQUIRED")
	}
	if to == 0 {
		return shared.Validation("date_to", "date_to is required").Reason("REQUIRED")
	}
	if from > to {
		return shared.Validation("date_to", "date_to must not be before date_from").Reason("DATE_RANGE_INVERTED")
	}
	if _, err := export.ParseFormat(string(format)); err != nil {
		return err
	}
	if _, ok := q.writers.Writer(format); !ok {
		return shared.Validation("format", "format is not supported yet").Reason("NOT_SUPPORTED")
	}
	return export.ValidatePath(path, format, zip)
}

// writeResult вызывает писателя формата; при zip — через zip.Writer с одним файлом внутри (Deflate).
func writeResult(ctx context.Context, w export.Writer, out io.Writer, src export.Source, format export.Format, path string,
	zipped bool, at shared.DateTime) error {
	if !zipped {
		return w.Write(ctx, &failWriter{w: out}, src)
	}
	zw := zip.NewWriter(out)
	entry, err := zw.CreateHeader(&zip.FileHeader{Name: export.ZipEntryName(path, format), Method: zip.Deflate,
		Modified: export.TimeOfDateTime(at)})
	if err != nil {
		return wrapWrite(err)
	}
	if err = w.Write(ctx, &failWriter{w: entry}, src); err != nil {
		return err
	}
	return wrapWrite(zw.Close())
}

// failWriter помечает ошибки записи как EXPORT_WRITE_FAILED (отличает их от ошибок чтения БД).
type failWriter struct{ w io.Writer }

func (f *failWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	return n, wrapWrite(err)
}

func wrapWrite(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := shared.AsError(err); ok {
		return err
	}
	return shared.ExportWriteFailed(err)
}

// countWriter считает байты, записанные в приёмник (размер итогового файла).
type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// countSource подставляет полные Info и считает выданные операции.
type countSource struct {
	export.Source
	info export.Info
	n    int64
}

func (s *countSource) Info(context.Context) (export.Info, error) { return s.info, nil }

func (s *countSource) Transactions(ctx context.Context) iter.Seq2[export.Transaction, error] {
	return func(yield func(export.Transaction, error) bool) {
		for t, err := range s.Source.Transactions(ctx) {
			if err == nil {
				s.n++
			}
			if !yield(t, err) {
				return
			}
		}
	}
}
