package commands

import (
	"testing"

	"github.com/dv-proj/ledger-it/internal/datatext"
)

// Тексты datatext покрывают ровно те счета, что создаёт план по умолчанию.
func TestDefaultChartTexts(t *testing.T) {
	for _, lang := range []string{datatext.RU, datatext.EN} {
		txt := datatext.For(lang).Chart
		if len(txt) != len(defaultChart) {
			t.Errorf("%s: %d texts, %d chart items", lang, len(txt), len(defaultChart))
		}
		for _, it := range defaultChart {
			if a, ok := txt[string(it.full)]; !ok || a.Name == "" || a.Note == "" {
				t.Errorf("%s: no text for %s", lang, it.full)
			}
		}
	}
}
