//go:build loadtest

package loadtest

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dv-proj/ledger-it/internal/database"
)

// Параметры прогона (флаги go test после списка пакетов; см. task loadtest).
var (
	flagMonths = flag.Int("months", 24, "number of months of history to generate")
	flagSeed   = flag.Int64("seed", 1, "seed of the random generator")
	flagDB     = flag.String("db", "", "path to keep the database file; empty - a temporary file removed at the end")
	flagCSV    = flag.String("csv", "", "path of the CSV file with the measurements; empty - a file in the temporary directory")
	flagStart  = flag.String("start", "2023-01", "first month of the history, YYYY-MM")
	flagWAL    = flag.Bool("wal", false, "use the WAL journal mode")
	flagCost   = flag.String("household-cost", "fifo", "cost method of the household goods group: fifo or average")
)

// TestLoadTest выполняет нагрузочный сценарий: месяц за месяцем создает историю использования и замеряет каждый вызов
// сервисного слоя; в конце печатает итоги и пишет CSV. Ошибки операций не прерывают прогон, но проваливают тест.
func TestLoadTest(t *testing.T) {
	if *flagMonths < 1 {
		t.Fatalf("months must be positive, got %d", *flagMonths)
	}
	start, err := time.Parse("2006-01", *flagStart)
	if err != nil {
		t.Fatalf("invalid start %q: %v", *flagStart, err)
	}
	dbPath, csvPath := *flagDB, *flagCSV
	if dbPath == "" {
		dbPath = filepath.Join(t.TempDir(), "loadtest"+database.Extension)
	}
	if csvPath == "" {
		// Файл должен остаться после теста, поэтому не t.TempDir().
		csvPath = filepath.Join(os.TempDir(), "loadtest.csv") //nolint:usetesting
	}
	ctx := context.Background()
	rec := newRecorder(os.Stdout)
	w := newWorld(ctx, t, rec, worldConfig{dbPath: database.Path(dbPath), seed: *flagSeed, start: start, wal: *flagWAL,
		cost: *flagCost})
	t.Cleanup(func() { _ = w.svc.Close() })

	fmt.Printf("Load test: %d months from %s, seed %d, database %s\n\n", *flagMonths, *flagStart, *flagSeed, dbPath)
	began := time.Now()
	for m := 0; m < *flagMonths; m++ {
		w.runMonth(m)
		rec.cur.dbSize = fileSize(dbPath)
		fmt.Println(rec.cur.progress())
	}
	fmt.Printf("\nElapsed: %s\n\n", time.Since(began).Round(time.Millisecond))
	rec.printTable()
	rec.printSummary()
	transfer := w.transfer()
	printTransfer(transfer)
	if err = writeTransferCSV(csvPath, transfer); err != nil {
		t.Errorf("write transfer csv: %v", err)
	}
	if err = rec.writeCSV(csvPath); err != nil {
		t.Errorf("write csv: %v", err)
	} else {
		fmt.Printf("CSV: %s\n", csvPath)
	}
	if *flagDB != "" {
		fmt.Printf("Database kept: %s\n", dbPath)
	}
	if rec.errors > 0 {
		t.Fatalf("%d operations failed", rec.errors)
	}
}

// fileSize возвращает размер файла БД вместе с журналом WAL.
func fileSize(path string) int64 {
	var total int64
	for _, p := range []string{path, path + "-wal"} {
		if st, err := os.Stat(p); err == nil {
			total += st.Size()
		}
	}
	return total
}
