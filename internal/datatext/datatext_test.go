package datatext

import (
	"reflect"
	"testing"
)

// Наборы RU и EN имеют одинаковую структуру: те же коды счетов и непустые тексты.
func TestSetsSameStructure(t *testing.T) {
	if len(ru.Chart) != len(en.Chart) {
		t.Fatalf("chart size: ru=%d en=%d", len(ru.Chart), len(en.Chart))
	}
	for code, a := range ru.Chart {
		b, ok := en.Chart[code]
		if !ok {
			t.Errorf("EN has no account %s", code)
		}
		if a.Name == "" || a.Note == "" || b.Name == "" || b.Note == "" {
			t.Errorf("account %s: empty text", code)
		}
	}
	for _, s := range []Set{ru, en} {
		v := reflect.ValueOf(s)
		for i := range v.NumField() {
			if f := v.Field(i); f.Kind() == reflect.String && f.String() == "" {
				t.Errorf("empty text %s", v.Type().Field(i).Name)
			}
		}
	}
	if For("").Closing != ru.Closing || For("EN_us").Closing != en.Closing || For("xx").Closing != ru.Closing {
		t.Error("For: wrong language selection")
	}
}

// Названия справочников: одинаковые ключи в RU и EN, непустые, в EN нет кириллицы.
func TestNamesSameKeys(t *testing.T) {
	for k, v := range namesRU {
		e, ok := namesEN[k]
		if !ok || e == "" || v == "" {
			t.Errorf("name %s: missing or empty (ru=%q en=%q)", k, v, e)
		}
	}
	for k := range namesEN {
		if _, ok := namesRU[k]; !ok {
			t.Errorf("RU has no name %s", k)
		}
	}
	for _, s := range []string{en.WarehouseCode, en.DebtCode} {
		if HasCyrillic(s) {
			t.Errorf("cyrillic in EN %q", s)
		}
	}
	for k, v := range namesEN {
		if HasCyrillic(v) {
			t.Errorf("cyrillic in EN name %s", k)
		}
	}
}
