package database

import (
	"fmt"
	"strconv"
	"time"
)

// dateTimeLayout - формат даты и времени в БД: целое YYYYMMDDhhmmss (UTC).
const dateTimeLayout = "20060102150405"

// userLocation - часовой пояс пользователя (настольное приложение: пояс процесса). Даты договоров (YYYYMMDD) и
// время суток черновиков - местные, моменты операций хранятся в UTC; тесты подменяют пояс.
var userLocation = time.Local

// FormatDateTime преобразует момент времени в целое YYYYMMDDhhmmss (UTC) для хранения в БД.
func FormatDateTime(t time.Time) int64 {
	v, err := strconv.ParseInt(t.UTC().Format(dateTimeLayout), 10, 64)
	if err != nil {
		// Формат всегда состоит из цифр; ошибка означала бы год вне 0000-9999.
		return 0
	}
	return v
}

// ParseDateTime преобразует целое YYYYMMDDhhmmss из БД в момент времени (UTC).
func ParseDateTime(v int64) (time.Time, error) {
	t, err := time.ParseInLocation(dateTimeLayout, strconv.FormatInt(v, 10), time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid stored date-time %d: %w", v, err)
	}
	return t, nil
}

// orNow возвращает момент dateTime (YYYYMMDDhhmmss UTC), а если он не задан (0) - текущий момент: так сохранение
// документов и операций заполняет пустой момент.
func orNow(dateTime int64) int64 {
	if dateTime == 0 {
		return FormatDateTime(now())
	}
	return dateTime
}
