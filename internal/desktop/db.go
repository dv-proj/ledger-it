package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// dbExt — расширение файлов БД.
const dbExt = ".ledger"

// sqliteHeader — сигнатура файла SQLite в первых 16 байтах.
const sqliteHeader = "SQLite format 3\x00"

// errNotDB — файл не является базой данных SQLite.
var errNotDB = errors.New("not a database")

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

// createDBFile создаёт полностью пустой файл БД (без таблиц, триггеров и версии схемы).
// Существующий файл усекается: перезапись подтверждена в диалоге сохранения.
func createDBFile(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}

	return f.Close() //nolint:wrapcheck // ошибка закрытия пустого файла
}

// checkDBFile проверяет, что path — обычный файл: пустой или с сигнатурой SQLite.
func checkDBFile(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	if !fi.Mode().IsRegular() {
		return errNotDB
	}

	if fi.Size() == 0 {
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	head := make([]byte, len(sqliteHeader))
	if _, err = io.ReadFull(f, head); err != nil || !bytes.Equal(head, []byte(sqliteHeader)) {
		return errNotDB
	}

	return nil
}

// dbFilters — фильтры файловых диалогов на текущем языке интерфейса.
func (a *App) dbFilters() []runtime.FileFilter {
	return []runtime.FileFilter{
		{DisplayName: a.t("native.filterDB"), Pattern: "*" + dbExt},
		{DisplayName: a.t("native.filterAll"), Pattern: "*"},
	}
}

// errText — локализованный текст ошибки открытия БД; прочие ошибки — как есть.
func (a *App) errText(err error) string {
	if errors.Is(err, errNotDB) {
		return a.t("error.notDb")
	}

	return err.Error()
}
