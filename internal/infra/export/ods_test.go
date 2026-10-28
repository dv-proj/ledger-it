package export

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"iter"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func TestODSSheetNames(t *testing.T) {
	b := &book{used: map[string]bool{}}
	long := strings.Repeat("Ж", 40)
	cases := []struct{ base, suffix, want string }{
		{"a:b\\c/d?e*f[g]h", "", "a_b_c_d_e_f_g_h"},
		{"'quoted'", "", "quoted"},
		{long, "", strings.Repeat("Ж", 31)},
		{long, " (2)", strings.Repeat("Ж", 27) + " (2)"},
		{"Info", "", "Info"},
		{"info", "", "info (2)"}, // уникальность без учёта регистра
		{"Current 2026-11-01 — 2026-11-30", "", "Current 2026-11-01 — 2026-11-30"},
	}
	for _, c := range cases {
		got := b.newName(c.base, c.suffix)
		if got != c.want || utf8.RuneCountInString(got) > maxSheetName {
			t.Errorf("newName(%q, %q) = %q, want %q", c.base, c.suffix, got, c.want)
		}
	}
}

func TestODSColumnsAndLinks(t *testing.T) {
	for _, c := range Columns {
		if _, ok := opsColTypes[c]; !ok {
			t.Errorf("column %s has no type", c)
		}
	}
	if len(opsColTypes) != len(Columns) {
		t.Errorf("opsColTypes %d, Columns %d", len(opsColTypes), len(Columns))
	}
	dicts := dictSheets(dx.Dictionaries{})
	named := map[string]bool{}
	for _, d := range dicts {
		for _, f := range d.named {
			if d.col(f) < 0 {
				t.Errorf("%s: named field %s is not a column", d.key, f)
			}
			named[rangeName(d.key, f)] = true
		}
	}
	for _, l := range opsLinks {
		if !slices.Contains(Columns, l.key) || l.name != "" && !slices.Contains(Columns, l.name) {
			t.Errorf("link %+v: no column", l)
		}
		if !named[rangeName(l.dict, l.field)] || l.name != "" && !named[rangeName(l.dict, "name")] {
			t.Errorf("link %+v: no named range", l)
		}
	}
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 34: "AI", 701: "ZZ", 702: "AAA"} {
		if got := colLetters(i); got != want {
			t.Errorf("colLetters(%d) = %q, want %q", i, got, want)
		}
	}
}

// Текст ячейки переживает запись: абзацы, пробелы, табуляция, спецсимволы XML; недопустимые символы заменяются.
func TestODSText(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                   "plain",
		"  a  b\tc ":              "  a  b\tc ",
		"x <y> & \"z\" 'w'\r\nl2": "x <y> & \"z\" 'w'\nl2",
		"bad\x01char":             "bad�char",
	} {
		var buf bytes.Buffer
		x := &xw{w: bufio.NewWriter(&buf)}
		x.raw(`<c xmlns:text="t">`)
		x.text(in)
		x.raw(`</c>`)
		if err := x.w.Flush(); err != nil || x.err != nil {
			t.Fatal(err, x.err)
		}
		if got := readText(t, buf.Bytes()); got != want {
			t.Errorf("text(%q) → %q, want %q (xml %s)", in, got, want, buf.String())
		}
	}
}

func readText(t *testing.T, b []byte) string {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(b))
	var s strings.Builder
	paras := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return s.String()
		} else if err != nil {
			t.Fatal(err)
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch e.Name.Local {
			case "p":
				if paras > 0 {
					s.WriteString("\n")
				}
				paras++
			case "s":
				n := 1
				for _, a := range e.Attr {
					if a.Name.Local == "c" {
						n = int(a.Value[0] - '0')
					}
				}
				s.WriteString(strings.Repeat(" ", n))
			case "tab":
				s.WriteString("\t")
			}
		case xml.CharData:
			s.Write(e)
		}
	}
}

// endlessSource — бесконечный поток операций; отменяет контекст на операции cancelAt.
type endlessSource struct {
	cancel   context.CancelFunc
	cancelAt int
	served   int
}

func (s *endlessSource) Info(context.Context) (dx.Info, error) {
	return dx.Info{AppVersion: "v", SchemaVersion: 1, FormatVersion: dx.FormatVersion, ExportedAt: 20261115120000,
		DateFrom: 20260101, DateTo: 20261231}, nil
}

func (s *endlessSource) Dictionaries(context.Context) (dx.Dictionaries, error) {
	return dx.Dictionaries{Periods: []dx.Period{{ID: 1, DateFrom: 20260101, DateTo: 20261231, Status: shared.PeriodOpen}}}, nil
}

func (s *endlessSource) Transactions(context.Context) iter.Seq2[dx.Transaction, error] {
	return func(yield func(dx.Transaction, error) bool) {
		for {
			s.served++
			if s.served == s.cancelAt {
				s.cancel()
			}
			if !yield(dx.Transaction{ID: shared.TransactionID(s.served), Date: 20260105, PeriodID: 1, IsDraft: true}, nil) {
				return
			}
		}
	}
}

// Отмена контекста прерывает запись на следующей операции.
func TestODSCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	src := &endlessSource{cancel: cancel, cancelAt: 50}
	err := NewODS(nil).Write(ctx, io.Discard, src)
	if !errors.Is(err, context.Canceled) || src.served != 50 {
		t.Fatalf("err %v, served %d", err, src.served)
	}
}
