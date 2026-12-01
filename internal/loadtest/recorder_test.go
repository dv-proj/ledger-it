//go:build loadtest

package loadtest

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// reportPrefix - префикс типа операции отчета: такие операции считаются отдельно от операций сценария.
const reportPrefix = "report_"

// maxLoggedErrors - сколько ошибок каждого типа операции печатается подробно; остальные только считаются.
const maxLoggedErrors = 5

// opStat - замеры одного типа операции за месяц.
type opStat struct {
	durs []time.Duration
	errs int
}

// monthStat - замеры одного месяца.
type monthStat struct {
	label  string
	ops    map[string]*opStat
	docs   int
	dbSize int64
}

// recorder копит замеры операций по месяцам и ошибки прогона.
type recorder struct {
	out     io.Writer
	months  []*monthStat
	cur     *monthStat
	errors  int
	logged  map[string]int
	skipped map[string]int
}

func newRecorder(out io.Writer) *recorder {
	return &recorder{out: out, logged: map[string]int{}, skipped: map[string]int{}}
}

// startMonth начинает замеры нового месяца.
func (r *recorder) startMonth(label string) {
	r.cur = &monthStat{label: label, ops: map[string]*opStat{}}
	r.months = append(r.months, r.cur)
}

// doc считает документ или операцию, созданные в текущем месяце.
func (r *recorder) doc() { r.cur.docs++ }

// add записывает замер операции op; failed - операция не удалась.
func (r *recorder) add(op string, d time.Duration, failed bool) {
	st := r.cur.ops[op]
	if st == nil {
		st = &opStat{}
		r.cur.ops[op] = st
	}
	st.durs = append(st.durs, d)
	if failed {
		st.errs++
		r.errors++
	}
}

// failure печатает ошибку операции (первые maxLoggedErrors каждого типа) и считает пропущенные.
func (r *recorder) failure(op string, vs []ledger.Violation, err error) {
	if r.logged[op] >= maxLoggedErrors {
		r.skipped[op]++
		return
	}
	r.logged[op]++
	var msg string
	switch {
	case err != nil:
		msg = err.Error()
	case len(vs) > 0:
		msg = fmt.Sprintf("violation %s (%s): %s", vs[0].Key, vs[0].Field, vs[0].Message)
		if len(vs) > 1 {
			msg += fmt.Sprintf(" (+%d more)", len(vs)-1)
		}
	}
	_, _ = fmt.Fprintf(r.out, "ERROR [%s] %s: %s\n", r.cur.label, op, msg)
}

// timed выполняет вызов API f и записывает его длительность; результат - вызов прошел без ошибки и нарушений.
func (r *recorder) timed(op string, f func() ([]ledger.Violation, error)) bool {
	start := time.Now()
	vs, err := f()
	d := time.Since(start)
	ok := err == nil && len(vs) == 0
	r.add(op, d, !ok)
	if !ok {
		r.failure(op, vs, err)
	}
	return ok
}

// call выполняет вызов API с нарушениями и записывает его длительность.
func call[T any](r *recorder, op string, f func() (T, []ledger.Violation, error)) (T, bool) {
	var res T
	ok := r.timed(op, func() ([]ledger.Violation, error) {
		var vs []ledger.Violation
		var err error
		res, vs, err = f()
		return vs, err
	})
	return res, ok
}

// query выполняет вызов API без нарушений (чтение) и записывает его длительность.
func query[T any](r *recorder, op string, f func() (T, error)) (T, bool) {
	return call(r, op, func() (T, []ledger.Violation, error) {
		res, err := f()
		return res, nil, err
	})
}

// summary - сводка набора замеров.
type summary struct {
	count, errs int
	total       time.Duration
	max         time.Duration
	p95         time.Duration
	durs        []time.Duration
}

func (s *summary) addAll(st *opStat) {
	s.count += len(st.durs)
	s.errs += st.errs
	for _, d := range st.durs {
		s.total += d
		s.max = max(s.max, d)
	}
	s.durs = append(s.durs, st.durs...)
}

func (s *summary) finish() {
	if len(s.durs) == 0 {
		return
	}
	sorted := append([]time.Duration(nil), s.durs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	s.p95 = sorted[int(math.Ceil(0.95*float64(len(sorted))))-1]
}

func (s summary) avg() time.Duration {
	if s.count == 0 {
		return 0
	}
	return s.total / time.Duration(s.count)
}

// summarize сводит замеры месяца: only - все ("all"), операции сценария ("ops") или отчеты ("reports").
func (m *monthStat) summarize(only string) summary {
	var s summary
	for op, st := range m.ops {
		isReport := strings.HasPrefix(op, reportPrefix)
		if only == "ops" && isReport || only == "reports" && !isReport {
			continue
		}
		s.addAll(st)
	}
	s.finish()
	return s
}

// opNames возвращает типы операций месяцев по возрастанию названия.
func (r *recorder) opNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, m := range r.months {
		for op := range m.ops {
			if !seen[op] {
				seen[op] = true
				names = append(names, op)
			}
		}
	}
	sort.Strings(names)
	return names
}

// ms форматирует длительность в миллисекундах.
func ms(d time.Duration) string { return fmt.Sprintf("%.2f", float64(d)/float64(time.Millisecond)) }

// dur форматирует длительность для таблицы: миллисекунды или секунды.
func dur(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return ms(d) + "ms"
}

// size форматирует размер файла в мегабайтах.
func size(n int64) string { return fmt.Sprintf("%.1fMB", float64(n)/(1<<20)) }

// tableHeader - заголовок таблицы по месяцам.
const tableHeader = "month\tops\tdocs\ttotal\tavg/op\tp95\treports\tdb size\terrors\t"

// row возвращает строку таблицы по месяцу.
func (m *monthStat) row() string {
	ops, reports := m.summarize("ops"), m.summarize("reports")
	all := m.summarize("all")
	return fmt.Sprintf("%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%d\t", m.label, ops.count, m.docs, dur(ops.total), dur(ops.avg()),
		dur(ops.p95), dur(reports.total), size(m.dbSize), all.errs)
}

// progress возвращает строку о ходе прогона: итог месяца.
func (m *monthStat) progress() string {
	ops, reports := m.summarize("ops"), m.summarize("reports")
	return fmt.Sprintf("%s: %d ops, %d docs, total %s, avg %s, reports %s, db %s, errors %d", m.label, ops.count, m.docs,
		dur(ops.total), dur(ops.avg()), dur(reports.total), size(m.dbSize), m.summarize("all").errs)
}

// printTable печатает таблицу по месяцам целиком.
func (r *recorder) printTable() {
	tw := tabwriter.NewWriter(r.out, 0, 0, 2, ' ', tabwriter.AlignRight)
	_, _ = fmt.Fprintln(tw, tableHeader)
	for _, m := range r.months {
		_, _ = fmt.Fprintln(tw, m.row())
	}
	_ = tw.Flush()
}

// ratio возвращает отношение last к first; 0, если first нулевой.
func ratio(last, first time.Duration) float64 {
	if first == 0 {
		return 0
	}
	return float64(last) / float64(first)
}

// printSummary печатает итог: тренд (последний месяц к первому) и пять самых медленных типов операций.
func (r *recorder) printSummary() {
	if len(r.months) == 0 {
		return
	}
	first, last := r.months[0], r.months[len(r.months)-1]
	f, l := first.summarize("ops"), last.summarize("ops")
	fr, lr := first.summarize("reports"), last.summarize("reports")
	_, _ = fmt.Fprintf(r.out, "\nTrend (last month / first month, %s / %s):\n", last.label, first.label)
	_, _ = fmt.Fprintf(r.out, "  average time per operation: %s -> %s (x%.2f)\n", dur(f.avg()), dur(l.avg()), ratio(l.avg(), f.avg()))
	_, _ = fmt.Fprintf(r.out, "  p95 time per operation:     %s -> %s (x%.2f)\n", dur(f.p95), dur(l.p95), ratio(l.p95, f.p95))
	_, _ = fmt.Fprintf(r.out, "  total time of operations:   %s -> %s (x%.2f)\n", dur(f.total), dur(l.total), ratio(l.total, f.total))
	_, _ = fmt.Fprintf(r.out, "  time of reports:            %s -> %s (x%.2f)\n", dur(fr.total), dur(lr.total), ratio(lr.total, fr.total))
	_, _ = fmt.Fprintf(r.out, "  database size:             %s -> %s\n", size(first.dbSize), size(last.dbSize))

	type opTotal struct {
		name        string
		all         summary
		first, last time.Duration
	}
	var tops []opTotal
	for _, name := range r.opNames() {
		var t, firstHalf, lastHalf summary
		o := opTotal{name: name}
		half := len(r.months) / 2
		for i, m := range r.months {
			st := m.ops[name]
			if st == nil {
				continue
			}
			t.addAll(st)
			if i < max(1, half) {
				firstHalf.addAll(st)
			}
			if i >= len(r.months)-max(1, half) {
				lastHalf.addAll(st)
			}
		}
		o.first, o.last = firstHalf.avg(), lastHalf.avg()
		t.finish()
		o.all = t
		tops = append(tops, o)
	}
	sort.SliceStable(tops, func(i, j int) bool { return tops[i].all.avg() > tops[j].all.avg() })
	for _, group := range []struct {
		title   string
		reports bool
	}{{"operations", false}, {"reports", true}} {
		_, _ = fmt.Fprintf(r.out, "\nTop 5 slowest %s by average time (trend: second half / first half of the run):\n", group.title)
		tw := tabwriter.NewWriter(r.out, 0, 0, 2, ' ', tabwriter.AlignRight)
		_, _ = fmt.Fprintln(tw, "operation\tcount\tavg\tp95\tmax\ttrend\t")
		shown := 0
		for _, o := range tops {
			if strings.HasPrefix(o.name, reportPrefix) != group.reports || shown == 5 {
				continue
			}
			shown++
			_, _ = fmt.Fprintf(tw, "%s\t%d\t%s\t%s\t%s\tx%.2f\t\n", o.name, o.all.count, dur(o.all.avg()), dur(o.all.p95),
				dur(o.all.max), ratio(o.last, o.first))
		}
		_ = tw.Flush()
	}
	for _, op := range sortedKeys(r.skipped) {
		_, _ = fmt.Fprintf(r.out, "%d more errors of %s were not printed\n", r.skipped[op], op)
	}
	_, _ = fmt.Fprintf(r.out, "\nErrors: %d\n", r.errors)
}

func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// writeCSV пишет замеры в CSV: сводки месяцев (scope=month, op=ALL|OPS|REPORTS) и замеры по типам операций
// (scope=op); размер БД и число документов - в строках ALL.
func (r *recorder) writeCSV(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create csv directory: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create csv file: %w", err)
	}
	w := csv.NewWriter(f)
	_ = w.Write([]string{"scope", "month", "op", "count", "errors", "total_ms", "avg_ms", "p95_ms", "max_ms", "docs", "db_bytes"})
	line := func(scope, month, op string, s summary, docs, db string) {
		_ = w.Write([]string{scope, month, op, strconv.Itoa(s.count), strconv.Itoa(s.errs), ms(s.total), ms(s.avg()), ms(s.p95),
			ms(s.max), docs, db})
	}
	for _, m := range r.months {
		for _, kind := range []string{"all", "ops", "reports"} {
			docs, db := "", ""
			if kind == "all" {
				docs, db = strconv.Itoa(m.docs), strconv.FormatInt(m.dbSize, 10)
			}
			line("month", m.label, strings.ToUpper(kind), m.summarize(kind), docs, db)
		}
		ops := make([]string, 0, len(m.ops))
		for op := range m.ops {
			ops = append(ops, op)
		}
		sort.Strings(ops)
		for _, op := range ops {
			var s summary
			s.addAll(m.ops[op])
			s.finish()
			line("op", m.label, op, s, "", "")
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		_ = f.Close()
		return fmt.Errorf("write csv: %w", err)
	}
	return f.Close()
}
