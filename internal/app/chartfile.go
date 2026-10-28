package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// EncodeChartFile сериализует план счетов в JSON с отступом в 2 пробела и завершающим переводом строки.
func EncodeChartFile(f chart.File) ([]byte, error) {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode chart file: %w", err)
	}
	return append(data, '\n'), nil
}

// DecodeChartFile разбирает JSON файла плана счетов; неизвестные поля, лишние данные после документа
// и ошибки синтаксиса и типов → VALIDATION (field = "file"). Содержательные проверки — chart.File.Validate.
func DecodeChartFile(data []byte) (chart.File, error) {
	var f chart.File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return chart.File{}, shared.Validation("file", "invalid chart file: "+err.Error()).With("reason", "BAD_JSON")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return chart.File{}, shared.Validation("file", "invalid chart file: unexpected data after the JSON document").With("reason", "BAD_JSON")
	}
	return f, nil
}
