package shared

import "time"

// Date — календарная дата в формате YYYYMMDD; 0 = «не задана».
type Date int32

// ParseDate проверяет, что v — реальная календарная дата YYYYMMDD.
func ParseDate(v int32) (Date, error) {
	y, m, d := int(v/10000), time.Month(v/100%100), int(v%100)
	if v <= 0 || y < 1 || y > 9999 || m < 1 || m > 12 || d < 1 || d > daysIn(y, m) {
		return 0, Validation("date", "invalid date, want YYYYMMDD").Reason("INVALID_DATE")
	}
	return Date(v), nil
}

func daysIn(y int, m time.Month) int { return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day() }

func (d Date) time() time.Time {
	return time.Date(int(d/10000), time.Month(d/100%100), int(d%100), 0, 0, 0, 0, time.UTC)
}

func dateOf(t time.Time) Date {
	return Date(t.Year()*10000 + int(t.Month())*100 + t.Day()) //nolint:gosec // год/месяц/день в диапазоне Date
}

// IsZero — дата не задана.
func (d Date) IsZero() bool { return d == 0 }

// AddDays сдвигает дату на n дней (n может быть отрицательным).
func (d Date) AddDays(n int) Date { return dateOf(d.time().AddDate(0, 0, n)) }

// Before — d раньше o.
func (d Date) Before(o Date) bool { return d < o }

// ParseDateTime проверяет значение YYYYMMDDhhmmss.
func ParseDateTime(v int64) (DateTime, error) {
	if v < 0 || v/1e6 > 99991231 {
		return 0, Validation("datetime", "invalid datetime, want YYYYMMDDhhmmss").Reason("INVALID_DATETIME")
	}
	if _, err := ParseDate(int32(v / 1e6)); err != nil {
		return 0, Validation("datetime", "invalid datetime, want YYYYMMDDhhmmss").Reason("INVALID_DATETIME")
	}
	h, mi, s := v/1e4%100, v/1e2%100, v%100
	if h > 23 || mi > 59 || s > 59 {
		return 0, Validation("datetime", "invalid datetime, want YYYYMMDDhhmmss").Reason("INVALID_DATETIME")
	}
	return DateTime(v), nil
}

// Date возвращает дату-компоненту момента времени.
func (t DateTime) Date() Date { return Date(t / 1e6) } //nolint:gosec // t/1e6 помещается в int32 (YYYYMMDD)
