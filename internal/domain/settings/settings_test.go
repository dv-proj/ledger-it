package settings

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func fixture() *Settings {
	return Restore([]Entry{
		{Key: shared.SettingAccountSeparator, ValueType: shared.ValueChar, Default: ":", HasDefault: true},
		{Key: shared.SettingBaseCommodityID, ValueType: shared.ValueRefCommodity, ReadOnly: true},
		{Key: shared.SettingInitializedAt, ValueType: shared.ValueDateTime, ReadOnly: true},
	})
}

func TestSeparatorAndDefaults(t *testing.T) {
	s := fixture()
	if s.Separator() != ":" || s.IsInitialized() {
		t.Fatal("defaults")
	}
	if _, ok := s.BaseCommodity(); ok {
		t.Fatal("base commodity must be unset")
	}
	if _, err := s.Set(shared.SettingAccountSeparator, "/"); err != nil || s.Separator() != "/" || len(s.Changed()) != 1 {
		t.Fatalf("set: %v", err)
	}
	for _, bad := range []shared.SettingValue{"|", " ", "ab", ""} {
		if _, err := s.Set(shared.SettingAccountSeparator, bad); !errors.Is(err, shared.ErrInvalidSeparator) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestReadonlyAndInit(t *testing.T) {
	s := fixture()
	if _, err := s.Set(shared.SettingBaseCommodityID, "1"); !errors.Is(err, shared.ErrImmutable) {
		t.Errorf("readonly: %v", err)
	}
	if _, err := s.Set("nope", "1"); !errors.Is(err, shared.ErrNotFound) {
		t.Errorf("unknown key: %v", err)
	}
	if err := s.Initialize(7, 20261027143005); err != nil {
		t.Fatal(err)
	}
	if id, ok := s.BaseCommodity(); !ok || id != 7 || !s.IsInitialized() {
		t.Fatal("initialized state")
	}
	if at, _ := s.InitializedAt(); at != 20261027143005 {
		t.Fatalf("at = %d", at)
	}
	if err := s.Initialize(8, 1); !errors.Is(err, shared.ErrConflict) {
		t.Errorf("second init: %v", err)
	}
}

func TestValueTypes(t *testing.T) {
	cases := []struct {
		t  shared.SettingValueType
		v  shared.SettingValue
		ok bool
	}{
		{shared.ValueString, "x", true}, {shared.ValueInt, "42", true}, {shared.ValueInt, "4.2", false},
		{shared.ValueBool, "true", true}, {shared.ValueBool, "1", false},
		{shared.ValueDate, "20240229", true}, {shared.ValueDate, "20230229", false},
		{shared.ValueDateTime, "20261027143005", true}, {shared.ValueDateTime, "20261027256000", false},
		{shared.ValueRefCommodity, "0", false}, {shared.ValueChar, "ab", false}, {shared.ValueChar, "ы", true},
	}
	for _, c := range cases {
		_, err := normalize("k", c.t, c.v)
		if (err == nil) != c.ok {
			t.Errorf("%s %q: err=%v", c.t, c.v, err)
		}
	}
}

func TestFormatSettings(t *testing.T) {
	s := Restore([]Entry{
		{Key: shared.SettingDateFormat, ValueType: shared.ValueString, Default: DefaultDateFormat, HasDefault: true},
		{Key: shared.SettingTimeFormat, ValueType: shared.ValueString, Default: DefaultTimeFormat, HasDefault: true},
	})
	for _, k := range []struct {
		key  shared.SettingKey
		good []string
		bad  []string
	}{
		{shared.SettingDateFormat, []string{"DD.MM.YYYY", "YYYY-MM-DD", "M/D/YY", "D MM YYYY"}, []string{"", "DD.MM", "DD.DD.YYYY", "DD.MM.YYYYa", "DDMM1YYYY"}},
		{shared.SettingTimeFormat, []string{"HH:mm:ss", "H:mm", "hh:mm A", "h.m.s a"}, []string{"", "HH", "HH:mm:ss:ss", "HH:mm AA", "HH-mm-x"}},
	} {
		for _, v := range k.good {
			if _, err := s.Set(k.key, shared.SettingValue(v)); err != nil {
				t.Errorf("%s %q: %v", k.key, v, err)
			}
		}
		for _, v := range k.bad {
			if _, err := s.Set(k.key, shared.SettingValue(v)); !errors.Is(err, shared.ErrValidation) {
				t.Errorf("%s %q: %v", k.key, v, err)
			}
		}
	}
}
