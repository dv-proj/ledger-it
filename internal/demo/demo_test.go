package demo

import (
	"testing"
	"time"
)

func TestPreviousMonth(t *testing.T) {
	cases := []struct {
		now         time.Time
		first, last int32
		month       string
	}{
		{time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC), 20260901, 20260930, "2026-09"},
		{time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), 20261201, 20261231, "2026-12"},
		{time.Date(2028, 3, 31, 0, 0, 0, 0, time.UTC), 20280201, 20280229, "2028-02"},
	}
	for _, c := range cases {
		d := previousMonth(c.now)
		if d.d1 != c.first || d.last != c.last || d.month != c.month {
			t.Errorf("%v: got %+v, want first=%d last=%d month=%s", c.now, d, c.first, c.last, c.month)
		}
	}
}
