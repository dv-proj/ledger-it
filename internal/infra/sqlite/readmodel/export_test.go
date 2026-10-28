package readmodel_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/infra/sqlite/readmodel"
	"github.com/dv-proj/ledger-it/internal/testdb"
)

// Постраничное чтение потока операций не зависит от размера пакета: порядок date, id, проводки по line_no.
func TestExportSourceBatches(t *testing.T) {
	ctx := context.Background()
	db := testdb.DB(t, testdb.EN)
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	kinds := func(context.Context, shared.LookupTable) ([]export.Kind, error) { return nil, nil }
	read := func(batch int) []export.Transaction {
		var res []export.Transaction
		src := readmodel.NewExportSource(conn, kinds, 20260101, 20271231).WithBatch(batch)
		for tx, err := range src.Transactions(ctx) {
			if err != nil {
				t.Fatal(err)
			}
			res = append(res, tx)
		}
		return res
	}
	whole := read(100_000)
	if len(whole) < 10 {
		t.Fatalf("demo too small: %d", len(whole))
	}
	for i := 1; i < len(whole); i++ {
		a, b := whole[i-1], whole[i]
		if a.Date > b.Date || (a.Date == b.Date && a.ID >= b.ID) {
			t.Fatalf("order broken at %d: %d/%d then %d/%d", i, a.Date, a.ID, b.Date, b.ID)
		}
	}
	for _, batch := range []int{1, 7} {
		if got := read(batch); !reflect.DeepEqual(got, whole) {
			t.Fatalf("batch %d: stream differs (%d vs %d txns)", batch, len(got), len(whole))
		}
	}
	// ранний выход из цикла не ломает источник
	n := 0
	for range readmodel.NewExportSource(conn, kinds, 20260101, 20271231).WithBatch(3).Transactions(ctx) {
		if n++; n == 2 {
			break
		}
	}
	// отменённый контекст → ошибка последним элементом
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	for _, err := range readmodel.NewExportSource(conn, kinds, 20260101, 20271231).Transactions(cctx) {
		if err == nil {
			t.Fatal("cancelled context must yield an error")
		}
	}
}
