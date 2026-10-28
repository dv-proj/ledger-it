package i18n_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestReasonKeys: каждый .Reason("КОД") в Go-коде имеет перевод reason.КОД в обеих локалях.
func TestReasonKeys(t *testing.T) {
	re := regexp.MustCompile(`\.Reason\("([A-Z0-9_]+)"\)`)
	root := filepath.Join("..", "..", "internal")
	var codes []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") ||
			strings.Contains(p, string(filepath.Separator)+"gen"+string(filepath.Separator)) {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			codes = append(codes, m[1])
		}
		return nil
	})
	if len(codes) == 0 {
		t.Fatal("no reasons found")
	}
	for _, loc := range []string{"RU_ru", "EN_us"} {
		b, err := os.ReadFile(filepath.Join("locales", loc+".json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range codes {
			if !strings.Contains(string(b), `"reason.`+c+`"`) {
				t.Errorf("%s: no translation for reason.%s", loc, c)
			}
		}
	}
}
