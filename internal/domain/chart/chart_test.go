package chart

import (
	"errors"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func parse(t *testing.T, s string) CodeTemplate {
	t.Helper()
	tpl, err := ParseTemplate(shared.TemplateText(s))
	if err != nil {
		t.Fatalf("ParseTemplate(%q): %v", s, err)
	}
	return tpl
}

func TestTemplateRender(t *testing.T) {
	d := TemplateData{ID: 4, Code: "HOME", Name: "Дом", CommodityID: 7, CommodityCode: "COFFEE", CommodityName: "Кофе в зёрнах"}
	cases := []struct{ tpl, want string }{
		{"Склад_{code}", "Склад_HOME"},
		{"{name}", "Дом"},
		{"{commodity_code}", "COFFEE"},
		{"{commodity_name}", "Кофе в зёрнах"},
		{"Долги_{id}_{commodity_code}", "Долги_4_COFFEE"},
		{"{name} ({commodity_code})", "Дом (COFFEE)"},
		{"{commodity_id}/{id}", "7/4"},
		{"{{code}}", "{code}"},
		{"{{{code}}}", "{HOME}"},
		{"plain", "plain"},
		{"", ""},
	}
	for _, c := range cases {
		if got := parse(t, c.tpl).Render(d); got != c.want {
			t.Errorf("Render(%q) = %q, want %q", c.tpl, got, c.want)
		}
	}
}

func TestTemplateSyntaxAndValidate(t *testing.T) {
	for _, s := range []string{"{code", "code}", "{co{de}", "a } b"} {
		if _, err := ParseTemplate(shared.TemplateText(s)); !errors.Is(err, shared.ErrValidation) {
			t.Errorf("ParseTemplate(%q): want VALIDATION, got %v", s, err)
		}
	}
	type tc struct {
		tpl   string
		scope TemplateScope
		ok    bool
	}
	for _, c := range []tc{
		{"{id}{code}{name}", ScopeGroup, true},
		{"{commodity_code}", ScopeGroup, false}, // commodity_* только в шаблонах листа
		{"{commodity_id}{commodity_code}{commodity_name}", ScopeItem, true},
		{"{unknown}", ScopeItem, false},
		{"A|B", ScopeItem, false},
		{"A:B", ScopeItem, false}, // текущий разделитель
		{"A/B", ScopeItem, true},
		{"{{a:b}}", ScopeItem, false},
	} {
		err := parse(t, c.tpl).Validate(c.scope, ":")
		if (err == nil) != c.ok || (err != nil && !errors.Is(err, shared.ErrValidation)) {
			t.Errorf("Validate(%q, %v) = %v, ok want %v", c.tpl, c.scope, err, c.ok)
		}
	}
}

func TestNormalizeCode(t *testing.T) {
	if c, err := NormalizeCode("  a|b:c d  ", ":"); err != nil || c != "a_b_c d" {
		t.Errorf("got %q %v", c, err)
	}
	long := strings.Repeat("я", 100)
	if c, _ := NormalizeCode(long, ":"); len([]rune(string(c))) != 64 {
		t.Errorf("truncate: %d", len([]rune(string(c))))
	}
	if c, _ := NormalizeCode(strings.Repeat("a", 63)+" bbb", ":"); c != shared.Code(strings.Repeat("a", 63)) {
		t.Errorf("trim after truncate: %q", c)
	}
	if _, err := NormalizeCode("   ", ":"); !errors.Is(err, shared.ErrValidation) {
		t.Errorf("empty: %v", err)
	}
}

func TestUniqueCode(t *testing.T) {
	used := map[shared.Code]bool{"A": true, "A_2": true}
	free := func(c shared.Code) bool { return used[c] }
	if got := UniqueCode("A", free); got != "A_3" {
		t.Errorf("got %q", got)
	}
	if got := UniqueCode("B", free); got != "B" {
		t.Errorf("got %q", got)
	}
	long := shared.Code(strings.Repeat("x", 64))
	used[long] = true
	if got := UniqueCode(long, free); len(got) != 64 || !strings.HasSuffix(string(got), "_2") {
		t.Errorf("long: %q", got)
	}
}

func TestPurposeSetTemplates(t *testing.T) {
	s := func(v string) *shared.TemplateText { t := shared.TemplateText(v); return &t }
	newPurpose := func() *Purpose {
		p, err := RestorePurpose(PurposeSnapshot{Kind: shared.PurposeDebtor, ItemCode: "Долги_{id}_{commodity_code}", ItemName: "{name}"})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := newPurpose()
	if err := p.SetTemplates(TemplatesPatch{ItemCode: s("X_{code}")}, ":"); err != nil || p.Snapshot().ItemCode != "X_{code}" || p.Snapshot().ItemName != "{name}" {
		t.Fatalf("partial update: %v %+v", err, p.Snapshot())
	}
	if err := p.SetTemplates(TemplatesPatch{GroupCode: s("G_{code}")}, ":"); !errors.Is(err, shared.ErrValidation) {
		t.Errorf("group code without name: %v", err)
	}
	if err := p.SetTemplates(TemplatesPatch{GroupCode: s("G_{code}"), GroupName: s("{name}")}, ":"); err != nil || !p.HasGroup() {
		t.Fatalf("set group: %v", err)
	}
	if err := p.SetTemplates(TemplatesPatch{ClearGroup: true}, ":"); err != nil || p.HasGroup() {
		t.Fatalf("clear group: %v", err)
	}
	for _, bad := range []TemplatesPatch{
		{ItemCode: s("a|b")}, {ItemCode: s("a:b")}, {ItemName: s("{nope}")}, {ItemCode: s("")},
		{GroupCode: s("{commodity_code}"), GroupName: s("x")}, {ClearGroup: true, GroupCode: s("x")},
	} {
		before := p.Snapshot()
		if err := p.SetTemplates(bad, ":"); !errors.Is(err, shared.ErrValidation) {
			t.Errorf("%+v: want VALIDATION, got %v", bad, err)
		}
		if p.Snapshot() != before {
			t.Errorf("%+v: failed update changed the purpose", bad)
		}
	}
	if err := p.SetTemplates(TemplatesPatch{ItemCode: s("a/b")}, "/"); !errors.Is(err, shared.ErrValidation) {
		t.Error("template with the current separator must be rejected")
	}
	if err := newPurpose().CheckSeparator("_"); !errors.Is(err, shared.ErrInvalidSeparator) {
		t.Errorf("CheckSeparator: %v", err)
	}
	if err := newPurpose().CheckSeparator(":"); err != nil {
		t.Errorf("CheckSeparator: %v", err)
	}
}

func TestNewAccountRules(t *testing.T) {
	base := NewAccountParams{Code: "CASH", Name: "Касса", Type: shared.TypeAsset, Role: shared.RoleCash, CommodityID: 1, Separator: ":"}
	if _, err := NewAccount(base); err != nil {
		t.Fatal(err)
	}
	mod := func(f func(*NewAccountParams)) NewAccountParams { p := base; f(&p); return p }
	bad := map[string]struct {
		p    NewAccountParams
		want error
	}{
		"empty code":             {mod(func(p *NewAccountParams) { p.Code = "" }), shared.ErrInvalidCode},
		"pipe in code":           {mod(func(p *NewAccountParams) { p.Code = "A|B" }), shared.ErrInvalidCode},
		"separator in code":      {mod(func(p *NewAccountParams) { p.Code = "A:B" }), shared.ErrInvalidCode},
		"no name":                {mod(func(p *NewAccountParams) { p.Name = " " }), shared.ErrValidation},
		"leaf without commodity": {mod(func(p *NewAccountParams) { p.CommodityID = 0 }), shared.ErrValidation},
		"group role on leaf":     {mod(func(p *NewAccountParams) { p.Role = shared.RoleGroup }), shared.ErrValidation},
		"leaf with purpose": {mod(func(p *NewAccountParams) { p.PurposeKind, p.PurposeID = shared.PurposeWarehouse, 1 }),
			shared.ErrValidation},
		"inventory without warehouse":  {mod(func(p *NewAccountParams) { p.Role = shared.RoleInventory }), shared.ErrValidation},
		"receivable without counterpt": {mod(func(p *NewAccountParams) { p.Role = shared.RoleReceivable }), shared.ErrValidation},
		"group with commodity":         {mod(func(p *NewAccountParams) { p.IsGroup, p.Role = true, shared.RoleGroup }), shared.ErrValidation},
		"purpose kind without id": {mod(func(p *NewAccountParams) {
			p.IsGroup, p.Role, p.CommodityID, p.PurposeKind = true, shared.RoleGroup, 0, shared.PurposeWarehouse
		}),
			shared.ErrValidation},
	}
	for name, c := range bad {
		if _, err := NewAccount(c.p); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	grp := mod(func(p *NewAccountParams) {
		p.IsGroup, p.Role, p.CommodityID, p.PurposeKind, p.PurposeID = true, shared.RoleGroup, 0, shared.PurposeWarehouse, 2
	})
	if _, err := NewAccount(grp); err != nil {
		t.Errorf("group with purpose: %v", err)
	}
}

func TestAccountClose(t *testing.T) {
	a, _ := NewAccount(NewAccountParams{Code: "C", Name: "n", Type: shared.TypeAsset, Role: shared.RoleCash, CommodityID: 1})
	if err := a.Close(20261001, 1); err != nil || a.ClosedOn() != 20261001 {
		t.Fatal(err)
	}
	a.Reopen(2)
	if a.ClosedOn() != 0 {
		t.Fatal("reopen")
	}
	s := a.Snapshot()
	s.BalanceQty = 5
	if err := Restore(s).Close(20261001, 1); !errors.Is(err, shared.ErrConflict) {
		t.Errorf("non-zero balance: %v", err)
	}
}

func TestAutoAccountPurposeImmutable(t *testing.T) {
	newGroup := func(auto bool) *Account {
		g, err := NewAccount(NewAccountParams{
			Code: "G", Name: "g", Type: shared.TypeAsset, Role: shared.RoleGroup, IsGroup: true,
			PurposeKind: shared.PurposeWarehouse, PurposeID: 2, IsAuto: auto, Separator: ":", Now: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	// автосчёт: смена назначения → IMMUTABLE, состояние не меняется
	auto := newGroup(true)
	before := auto.Snapshot()
	if err := auto.SetPurpose(shared.PurposeDebtor, 2, 2); !errors.Is(err, shared.ErrImmutable) {
		t.Errorf("auto: change kind: want IMMUTABLE, got %v", err)
	}
	if err := auto.SetPurpose(shared.PurposeWarehouse, 3, 2); !errors.Is(err, shared.ErrImmutable) {
		t.Errorf("auto: change id: want IMMUTABLE, got %v", err)
	}
	if err := auto.SetPurpose("", 0, 2); !errors.Is(err, shared.ErrImmutable) {
		t.Errorf("auto: clear purpose: want IMMUTABLE, got %v", err)
	}
	if auto.Snapshot() != before {
		t.Error("rejected update changed the auto account")
	}
	// повтор того же значения допустим
	if err := auto.SetPurpose(shared.PurposeWarehouse, 2, 2); err != nil {
		t.Errorf("auto: same purpose: %v", err)
	}
	// ручной счёт: смена назначения разрешена
	manual := newGroup(false)
	if err := manual.SetPurpose(shared.PurposeDebtor, 5, 2); err != nil || manual.PurposeID() != 5 {
		t.Errorf("manual: change purpose: %v", err)
	}
}
