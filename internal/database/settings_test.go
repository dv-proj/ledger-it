package database

import (
	"errors"
	"testing"

	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// settingsEnv создает БД с тестовым планом счетов и возвращает текущие настройки как обновление.
func settingsEnv(t *testing.T) (*testEnv, SettingsUpdate) {
	t.Helper()
	env := newTestEnv(t)
	p := env.params()
	p.TestData = true
	env.create("a.ledgerit", p, Options{})
	st, err := env.svc.Settings(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return env, SettingsUpdate{Title: st.Title, DefaultCurrency: st.DefaultCurrency, Language: st.Language,
		CodeSeparator: st.CodeSeparator, DateFormat: st.DateFormat, TimeFormat: st.TimeFormat,
		DecimalSeparator: st.DecimalSeparator}
}

func TestUpdateSettings(t *testing.T) {
	env, u := settingsEnv(t)
	before, err := env.svc.Settings(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	fullCodes := env.queryStr("SELECT group_concat(full_code) FROM ledger_accounts")
	u.Title, u.DefaultCurrency, u.Language = "Work", "EUR", "ru_RU"
	u.CodeSeparator, u.DateFormat, u.TimeFormat, u.DecimalSeparator = "/", "DD.MM.YYYY", "hh:mm", ","
	vs, err := env.svc.UpdateSettings(env.ctx, u)
	if err != nil || len(vs) != 0 {
		t.Fatalf("UpdateSettings: violations = %+v, err = %v", vs, err)
	}
	after, err := env.svc.Settings(env.ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{CreatedAt: before.CreatedAt, Title: "Work", DefaultCurrency: "EUR", Language: "ru_RU",
		CodeSeparator: "/", DateFormat: "DD.MM.YYYY", TimeFormat: "hh:mm", DecimalSeparator: ","}
	if after != want {
		t.Errorf("settings = %+v, want %+v", after, want)
	}
	if env.queryInt("SELECT count(*) FROM settings") != 1 || env.queryInt("SELECT id FROM settings") != 1 {
		t.Error("the settings row must stay single with id = 1")
	}
	if got := env.queryStr("SELECT group_concat(full_code) FROM ledger_accounts"); got != fullCodes {
		t.Errorf("full codes changed: %q, want %q", got, fullCodes)
	}
}

func TestUpdateSettingsViolations(t *testing.T) {
	tests := []struct {
		name      string
		mutate    func(u *SettingsUpdate)
		prepare   string // запрос, подготавливающий данные
		wantField string
		wantKey   string
		wantParam string
	}{
		{name: "title", mutate: func(u *SettingsUpdate) { u.Title = " " }, wantField: "title",
			wantKey: ledger.KeyTitleRequired},
		{name: "language", mutate: func(u *SettingsUpdate) { u.Language = "" }, wantField: "language",
			wantKey: ledger.KeyLanguageUnknown},
		{name: "unknown currency", mutate: func(u *SettingsUpdate) { u.DefaultCurrency = "QQQ" },
			wantField: "default_currency_id", wantKey: "error.default_currency_unknown", wantParam: "QQQ"},
		{name: "code separator", mutate: func(u *SettingsUpdate) { u.CodeSeparator = "a" }, wantField: "code_separator",
			wantKey: ledger.KeySeparatorInvalid},
		{name: "date format", mutate: func(u *SettingsUpdate) { u.DateFormat = "YYYY" }, wantField: "date_format",
			wantKey: "error.date_format_invalid"},
		{name: "time format", mutate: func(u *SettingsUpdate) { u.TimeFormat = "mm:ss" }, wantField: "time_format",
			wantKey: "error.time_format_invalid"},
		{name: "decimal separator", mutate: func(u *SettingsUpdate) { u.DecimalSeparator = ".." },
			wantField: "decimal_separator", wantKey: "error.decimal_separator_invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env, u := settingsEnv(t)
			if tt.prepare != "" {
				if err := env.exec(tt.prepare); err != nil {
					t.Fatal(err)
				}
			}
			before, err := env.svc.Settings(env.ctx)
			if err != nil {
				t.Fatal(err)
			}
			tt.mutate(&u)
			for _, run := range []func() ([]ledger.Violation, error){
				func() ([]ledger.Violation, error) { return env.svc.ValidateSettings(env.ctx, u) },
				func() ([]ledger.Violation, error) { return env.svc.UpdateSettings(env.ctx, u) },
			} {
				vs, err := run()
				if err != nil {
					t.Fatal(err)
				}
				if len(vs) != 1 || vs[0].Field != tt.wantField || vs[0].Key != tt.wantKey || vs[0].Message == "" {
					t.Fatalf("violations = %+v, want %s %s", vs, tt.wantField, tt.wantKey)
				}
				if tt.wantParam != "" {
					for _, got := range vs[0].Params {
						if got != tt.wantParam {
							t.Errorf("params = %v, want value %q", vs[0].Params, tt.wantParam)
						}
					}
				}
			}
			after, err := env.svc.Settings(env.ctx)
			if err != nil || after != before {
				t.Errorf("settings changed on violations: %+v -> %+v (%v)", before, after, err)
			}
		})
	}
}

func TestUpdateSettingsKeepsSameSeparator(t *testing.T) {
	// Неизменный разделитель не проверяется на конфликт с кодами: старые данные не блокируют сохранение остальных полей.
	env, u := settingsEnv(t)
	if err := env.exec("UPDATE ledger_accounts SET code = 'a:b' WHERE lft = 1"); err != nil {
		t.Fatal(err)
	}
	u.Title = "Renamed"
	if vs, err := env.svc.UpdateSettings(env.ctx, u); err != nil || len(vs) != 0 {
		t.Fatalf("violations = %+v, err = %v", vs, err)
	}
}

func TestSettingsWithoutDatabase(t *testing.T) {
	svc := New()
	ctx := t.Context()
	if _, err := svc.Settings(ctx); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("Settings: err = %v", err)
	}
	if _, err := svc.ValidateSettings(ctx, SettingsUpdate{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("ValidateSettings: err = %v", err)
	}
	if _, err := svc.UpdateSettings(ctx, SettingsUpdate{}); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("UpdateSettings: err = %v", err)
	}
}

// Текущий язык БД без локали (внешний файл не найден) не мешает сохранению настроек; смена на неизвестный - нарушение.
func TestUpdateSettingsKeepsMissingLanguage(t *testing.T) {
	env, u := settingsEnv(t)
	if _, err := env.svc.DB().ExecContext(env.ctx, `UPDATE settings SET language = 'de_DE' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	u.Language = "de_DE"
	u.Title = "Renamed"
	vs, err := env.svc.UpdateSettings(env.ctx, u)
	if err != nil || len(vs) > 0 {
		t.Fatalf("keep language: vs=%v err=%v", vs, err)
	}
	u.Language = i18n.Lang("fr_FR")
	vs, err = env.svc.UpdateSettings(env.ctx, u)
	if err != nil || len(vs) != 1 || vs[0].Key != ledger.KeyLanguageUnknown {
		t.Fatalf("change to unknown: vs=%v err=%v", vs, err)
	}
}
