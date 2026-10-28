package desktop

import (
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/dv-proj/ledger-it/internal/infra/sqlite"
)

// dbExt — расширение файлов БД.
const dbExt = ".ledger"

// withDBExt добавляет к пути расширение dbExt, если его нет.
func withDBExt(path string) string {
	if !strings.EqualFold(filepath.Ext(path), dbExt) {
		path += dbExt
	}

	return path
}

// defaultDBName — имя файла новой БД по умолчанию: «Legder It YYYY-MM-DD.ledger».
func defaultDBName() string {
	return appTitle + " " + time.Now().Format(time.DateOnly) + dbExt
}

// dbFilters — фильтры файловых диалогов на текущем языке интерфейса.
func (a *App) dbFilters() []runtime.FileFilter {
	return []runtime.FileFilter{
		{DisplayName: a.t("native.filterDB"), Pattern: "*" + dbExt},
		{DisplayName: a.t("native.filterAll"), Pattern: "*"},
	}
}

// exportFilters — фильтры диалога сохранения экспорта: файлы с расширением ext (без точки) и все файлы.
func (a *App) exportFilters(ext string) []runtime.FileFilter {
	return []runtime.FileFilter{
		{DisplayName: a.t("native.filterExport") + " (*." + ext + ")", Pattern: "*." + ext},
		{DisplayName: a.t("native.filterAll"), Pattern: "*"},
	}
}

// errText — локализованный текст ошибки открытия БД; прочие ошибки — как есть.
func (a *App) errText(err error) string {
	switch {
	case errors.Is(err, sqlite.ErrNewerDB):
		return a.t("error.newerDb")
	case errors.Is(err, sqlite.ErrNotLedgerDB):
		return a.t("error.notLedgerDb")
	}

	return err.Error()
}
