package desktop

import (
	"os"
	"path/filepath"
)

// LastExportPath возвращает полный путь последнего успешного экспорта (пусто, если его не было).
func (a *App) LastExportPath() string {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.state.ExportPath
}

// SaveLastExportPath запоминает путь успешного экспорта в state.json.
func (a *App) SaveLastExportPath(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.state.ExportPath = path
	a.saveStateLocked()
}

// exportDir — каталог последнего экспорта, если он существует, иначе документы пользователя.
func (a *App) exportDir() string {
	if p := a.LastExportPath(); p != "" {
		dir := filepath.Dir(p)
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}

	return documentsDir()
}
