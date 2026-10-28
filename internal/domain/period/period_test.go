package period

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func TestSeriesMonthsClamp(t *testing.T) {
	got, err := Series(20260131, UnitMonth, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]shared.Date{{20260131, 20260227}, {20260228, 20260330}, {20260331, 20260429}}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("series %v, want %v", got, want)
		}
	}
	for _, bad := range []struct{ step, count int32 }{{-1, 1}, {1, 0}, {1, 1001}} {
		if _, err := Series(20260101, UnitDay, bad.step, bad.count); err == nil {
			t.Errorf("step=%d count=%d: want error", bad.step, bad.count)
		}
	}
}

func TestClosingTransaction(t *testing.T) {
	p, _ := New(20261001, 20261031, "")
	p.Stored(7)
	tx, err := ClosingTransaction(p, 1, 99, []Balance{{10, -50, -50}, {11, 12, 12}, {12, 0, 0}}, 20261031000000, ClosingTexts{})
	if err != nil {
		t.Fatal(err)
	}
	ps := tx.Postings()
	if len(ps) != 3 || ps[0].Value != 50 || ps[1].Value != -12 || ps[2].AccountID != 99 || ps[2].Value != -38 {
		t.Fatalf("postings %+v", ps)
	}
	if h := tx.Header(); h.PeriodID != 7 || h.Kind != shared.KindClosing || h.Date != 20261031 {
		t.Fatalf("header %+v", h)
	}
	if tx, err := ClosingTransaction(p, 1, 99, nil, 0, ClosingTexts{}); tx != nil || err != nil {
		t.Fatalf("empty: %v %v", tx, err)
	}
	// доходы и расходы взаимно гасятся: строки retained не нужно
	tx, err = ClosingTransaction(p, 1, 99, []Balance{{10, -5, -5}, {11, 5, 5}}, 0, ClosingTexts{})
	if err != nil || len(tx.Postings()) != 2 {
		t.Fatalf("netted: %v %v", tx, err)
	}
}

func TestFollows(t *testing.T) {
	a, _ := New(20261001, 20261031, "")
	b, _ := New(20261101, 20261130, "")
	c, _ := New(20261102, 20261130, "")
	if b.CheckFollows(a) != nil || b.CheckFollows(nil) != nil || c.CheckFollows(a) == nil {
		t.Fatal("follows")
	}
	if _, err := New(20261031, 20261001, ""); err == nil {
		t.Fatal("reversed dates")
	}
}
