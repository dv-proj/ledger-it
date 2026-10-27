package desktop

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// documentsDir возвращает каталог документов пользователя, если он есть, иначе домашний каталог.
func documentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}

	candidates := []string{filepath.Join(home, "Documents")}

	if cfg, cerr := os.UserConfigDir(); cerr == nil {
		if dir := xdgDocumentsDir(filepath.Join(cfg, "user-dirs.dirs"), home); dir != "" {
			candidates = append([]string{dir}, candidates...)
		}
	}

	for _, dir := range candidates {
		if fi, serr := os.Stat(dir); serr == nil && fi.IsDir() {
			return dir
		}
	}

	return home
}

// xdgDocumentsDir читает XDG_DOCUMENTS_DIR из файла user-dirs.dirs (Linux);
// пусто, если файла или переменной нет.
func xdgDocumentsDir(path, home string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		value, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "XDG_DOCUMENTS_DIR=")
		if !ok {
			continue
		}

		value = strings.Trim(value, `"`)
		value = strings.Replace(value, "$HOME", home, 1)

		if !filepath.IsAbs(value) {
			return ""
		}

		return filepath.Clean(value)
	}

	return ""
}
