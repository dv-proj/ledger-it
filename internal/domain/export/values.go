package export

import (
	"time"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// LayoutISODateTime — layout даты-времени ODS (office:date-value).
const LayoutISODateTime = "2006-01-02T15:04:05"

// Decimal возвращает десятичную запись v по scale: целочисленно, без float, без разделителей тысяч
// («-1250.50», «3» при scale 0, «-0.05»).
func Decimal(v int64, scale shared.Scale) string { return shared.Format(shared.Quantity(v), scale) }

// QtyString — десятичная запись количества проводки по scale её commodity.
func QtyString(q shared.Quantity, scale shared.Scale) string { return shared.Format(q, scale) }

// ValueString — десятичная запись стоимости по scale базовой валюты.
func ValueString(a shared.Amount, scale shared.Scale) string {
	return shared.Format(shared.Quantity(a), scale)
}

// TimeOfDate переводит дату в момент 00:00 UTC (для форматирования).
func TimeOfDate(d shared.Date) time.Time {
	return time.Date(int(d/10000), time.Month(d/100%100), int(d%100), 0, 0, 0, 0, time.UTC)
}

// TimeOfDateTime переводит момент YYYYMMDDhhmmss в time.Time без пояса (UTC, как хранится).
func TimeOfDateTime(t shared.DateTime) time.Time {
	v := int64(t)
	return time.Date(int(v/1e10), time.Month(v/1e8%100), int(v/1e6%100), int(v/1e4%100), int(v/1e2%100), int(v%100), 0, time.UTC)
}

// DateString — дата в layout time.DateOnly; "" для незаданной (0).
func DateString(d shared.Date) string {
	if d == 0 {
		return ""
	}
	return TimeOfDate(d).Format(time.DateOnly)
}

// DateTimeString — момент в layout time.DateTime без пояса; "" для незаданного (0).
func DateTimeString(t shared.DateTime) string {
	if t == 0 {
		return ""
	}
	return TimeOfDateTime(t).Format(time.DateTime)
}

// DateTimeISOString — момент для ODS (YYYY-MM-DDThh:mm:ss); "" для незаданного (0).
func DateTimeISOString(t shared.DateTime) string {
	if t == 0 {
		return ""
	}
	return TimeOfDateTime(t).Format(LayoutISODateTime)
}
