package export

import (
	"path/filepath"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Format — формат файла выгрузки.
type Format string

// Поддерживаемые форматы.
const (
	FormatJSON Format = "json"
	FormatCSV  Format = "csv"
	FormatODS  Format = "ods"
)

// ZipExt — расширение архива.
const ZipExt = ".zip"

// Formats — все форматы.
var Formats = []Format{FormatJSON, FormatCSV, FormatODS}

// ParseFormat проверяет код формата.
func ParseFormat(s string) (Format, error) {
	for _, f := range Formats {
		if string(f) == s {
			return f, nil
		}
	}
	return "", shared.Validation("format", "format must be one of json, csv, ods").Reason("UNKNOWN_FORMAT")
}

// Ext возвращает расширение файла формата с точкой.
func (f Format) Ext() string { return "." + string(f) }

// ValidatePath — чистая проверка пути без обращения к ФС: абсолютный, непустое имя,
// расширение по формату (при zip — .zip). Наличие каталога проверяет Sink.Create.
func ValidatePath(path string, f Format, zip bool) error {
	if path == "" {
		return shared.Validation("path", "path is required").Reason("REQUIRED")
	}
	if !filepath.IsAbs(path) {
		return shared.Validation("path", "path must be absolute").Reason("PATH_NOT_ABSOLUTE")
	}
	want := f.Ext()
	if zip {
		want = ZipExt
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	if !strings.EqualFold(ext, want) {
		return shared.Validation("path", "path must have extension "+want).Reason("WRONG_EXTENSION").With("want", want)
	}
	if base == ext {
		return shared.Validation("path", "file name is empty").Reason("FILE_NAME_EMPTY")
	}
	return nil
}

// ZipEntryName — имя единственного файла в архиве: имя path без .zip плюс расширение формата.
func ZipEntryName(path string, f Format) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base)) + f.Ext()
}
