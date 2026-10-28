package export

import (
	"context"
	"io"
	"iter"
)

// Source — источник данных выгрузки; живёт внутри одной read-транзакции (консистентный снимок).
type Source interface {
	// Info возвращает сведения о выгрузке.
	Info(ctx context.Context) (Info, error)
	// Dictionaries возвращает справочники целиком.
	Dictionaries(ctx context.Context) (Dictionaries, error)
	// Transactions отдаёт операции диапазона потоком: date ASC, id ASC, проводки внутри по line_no.
	// Весь набор в памяти не собирается; ошибка отдаётся последним элементом, после неё поток завершён.
	Transactions(ctx context.Context) iter.Seq2[Transaction, error]
}

// Writer — писатель формата: пишет всю выгрузку в w; о файлах ничего не знает.
type Writer interface {
	Write(ctx context.Context, w io.Writer, src Source) error
}

// Writers — реестр писателей по формату.
type Writers interface {
	// Writer возвращает писателя формата; false — формат не поддерживается.
	Writer(f Format) (Writer, bool)
}

// Registry — простой реестр писателей; регистрируется в composition root (internal/server).
type Registry map[Format]Writer

var _ Writers = Registry(nil)

// Register добавляет (или заменяет) писателя формата.
func (r Registry) Register(f Format, w Writer) { r[f] = w }

// Writer возвращает писателя формата.
func (r Registry) Writer(f Format) (Writer, bool) {
	w, ok := r[f]
	return w, ok
}
