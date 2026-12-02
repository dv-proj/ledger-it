//go:build loadtest

package loadtest

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"github.com/dv-proj/ledger-it/internal/api"
	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
)

// transferRuns - число повторов каждого запроса передачи данных: в таблицу идет среднее.
const transferRuns = 3

// transferMonths - глубина окна проверки передачи данных: не более стольких последних месяцев истории.
const transferMonths = 6

// transferRow - замер одного запроса списка через JSON-RPC за последние месяцы истории.
type transferRow struct {
	name  string
	rows  int           // число элементов верхнего списка ответа
	bytes int           // размер ответа JSON-RPC
	rpc   time.Duration // сервер: сервисный слой, преобразование в protobuf, JSON (jsonrpc.Server.Handle)
	parse time.Duration // разбор ответа как JSON на стороне получателя (замена JSON.parse во фронтенде)
}

// rpcServer собирает диспетчер JSON-RPC со списками документов поверх сервисного слоя БД (как main.go, но только нужное).
func (w *world) rpcServer() *jsonrpc.Server {
	rpc := jsonrpc.NewServer(slog.New(slog.NewTextHandler(io.Discard, nil)))
	ledgerpb.RegisterBatchServiceServer(rpc, api.NewBatchService(w.svc))
	ledgerpb.RegisterPurchServiceServer(rpc, api.NewPurchService(w.svc))
	ledgerpb.RegisterSalesServiceServer(rpc, api.NewSalesService(w.svc))
	ledgerpb.RegisterInventServiceServer(rpc, api.NewInventService(w.svc))
	ledgerpb.RegisterExchangeServiceServer(rpc, api.NewExchangeService(w.svc))
	ledgerpb.RegisterAccountMovementServiceServer(rpc, api.NewAccountMovementService(w.svc))
	return rpc
}

// transfer после прогона всей истории запрашивает через JSON-RPC (как фронтенд) списки документов и «Проводки ГК» за
// последние месяцы (не более transferMonths и не раньше начала истории) и замеряет время ответа сервера, размер ответа и
// время его разбора как JSON. Ошибка запроса считается ошибкой прогона.
func (w *world) transfer() []transferRow {
	last := w.monthStart // начало последнего месяца истории
	from := last.AddDate(0, 1-transferMonths, 0)
	if from.Before(w.cfg.start) {
		from = w.cfg.start
	}
	to := last.AddDate(0, 1, 0).Add(-time.Second)
	f, t := dt(from), dt(to)
	rpc := w.rpcServer()
	var res []transferRow
	run := func(name, method string, req proto.Message) {
		params, err := protojson.Marshal(req)
		if err != nil {
			w.t.Fatalf("marshal %s request: %v", name, err)
		}
		raw := []byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params))
		row := transferRow{name: name}
		for i := 0; i < transferRuns; i++ {
			start := time.Now()
			out := rpc.Handle(context.Background(), raw)
			row.rpc += time.Since(start)
			start = time.Now()
			var v struct {
				Result map[string]json.RawMessage `json:"result"`
				Error  *jsonrpc.Error             `json:"error"`
			}
			err = json.Unmarshal(out, &v)
			row.parse += time.Since(start)
			if err == nil && v.Error != nil {
				err = v.Error
			}
			if err != nil {
				w.rec.errors++
				w.rec.failure("transfer_"+name, nil, err)
				return
			}
			row.bytes = len(out)
			row.rows = 0
			for _, list := range v.Result {
				var items []json.RawMessage
				if json.Unmarshal(list, &items) == nil {
					row.rows = len(items)
				}
			}
		}
		row.rpc /= transferRuns
		row.parse /= transferRuns
		res = append(res, row)
	}
	run("gl_entries", "ledger.BatchService.ListBatches", &ledgerpb.ListBatchesRequest{DateFrom: f, DateTo: t})
	run("purch", "ledger.PurchService.ListPurchTables", &ledgerpb.ListPurchTablesRequest{DateFrom: f, DateTo: t})
	run("sales", "ledger.SalesService.ListSalesTables", &ledgerpb.ListSalesTablesRequest{DateFrom: f, DateTo: t})
	run("invent", "ledger.InventService.ListInventJournals", &ledgerpb.ListInventJournalsRequest{DateFrom: f, DateTo: t})
	run("exchange", "ledger.ExchangeService.ListExchanges", &ledgerpb.ListExchangesRequest{DateFrom: f, DateTo: t})
	run("movement", "ledger.AccountMovementService.ListAccountMovements", &ledgerpb.ListAccountMovementsRequest{DateFrom: f, DateTo: t})
	fmt.Printf("Data transfer: lists for %s .. %s (average of %d runs)\n", from.Format("2006-01"), last.Format("2006-01"), transferRuns)
	return res
}

// printTransfer печатает таблицу замеров передачи данных.
func printTransfer(rows []transferRow) {
	fmt.Printf("  %-12s %7s %10s %10s %10s\n", "list", "items", "bytes", "server", "parse")
	for _, r := range rows {
		fmt.Printf("  %-12s %7d %10s %10s %10s\n", r.name, r.rows, kb(r.bytes), dur(r.rpc), dur(r.parse))
	}
	fmt.Println()
}

// writeTransferCSV пишет замеры передачи данных в файл рядом с основным CSV (суффикс -transfer).
func writeTransferCSV(path string, rows []transferRow) error {
	ext := filepath.Ext(path)
	f, err := os.Create(path[:len(path)-len(ext)] + "-transfer" + ext)
	if err != nil {
		return fmt.Errorf("create transfer csv file: %w", err)
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"list", "items", "bytes", "server_ms", "parse_ms"})
	for _, r := range rows {
		_ = w.Write([]string{r.name, strconv.Itoa(r.rows), strconv.Itoa(r.bytes), ms(r.rpc), ms(r.parse)})
	}
	w.Flush()
	if err = w.Error(); err != nil {
		_ = f.Close()
		return fmt.Errorf("write transfer csv: %w", err)
	}
	return f.Close()
}

// kb форматирует размер ответа: килобайты или мегабайты.
func kb(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1fMB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1fKB", float64(n)/(1<<10))
}
