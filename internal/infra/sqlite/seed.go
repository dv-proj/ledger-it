package sqlite

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/dict"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// seeder записывает строки справочных таблиц и начальные настройки (вызывается из System.Init).
type seeder struct{ q dbtx }

// Seed наполняет справочники названиями на языке txt. Повторный вызов ничего не меняет (INSERT OR IGNORE).
func (s seeder) Seed(ctx context.Context, txt datatext.Set) error {
	return seedAll(ctx, s.q, txt)
}

// SeedLookups наполняет справочники БД (для тестов, где System.Init не вызывается).
func SeedLookups(ctx context.Context, q dbtx, txt datatext.Set) error { return seedAll(ctx, q, txt) }

func seedAll(ctx context.Context, q dbtx, txt datatext.Set) error {
	name := func(t shared.LookupTable, code string) string { return txt.Names[dict.Key(t, code)] }
	exec := func(query string, args ...any) error {
		_, err := q.ExecContext(ctx, "INSERT OR IGNORE INTO "+query, args...)
		return mapErr(err)
	}
	// порядок учитывает внешние ключи
	for i, r := range dict.AccountTypes {
		if err := exec("account_types (type, name, normal_sign, sort_order) VALUES (?, ?, ?, ?)",
			string(r.Type), name(shared.TableAccountTypes, string(r.Type)), r.NormalSign, i+1); err != nil {
			return err
		}
	}
	for _, r := range dict.AccountRoles {
		sort := 0 // у group — 0, у остальных — номер роли внутри типа
		if r.Role != shared.RoleGroup {
			sort = roleIndexInType(r)
		}
		if err := exec("account_roles (role, type, name, sort_order) VALUES (?, ?, ?, ?)",
			string(r.Role), string(r.Type), name(shared.TableAccountRoles, string(r.Role)), sort); err != nil {
			return err
		}
	}
	for _, step := range []struct {
		table, col string
		codes      []string
	}{
		{"commodity_kinds", "kind", toStrings(dict.CommodityKinds)},
		{"transaction_kinds", "kind", toStrings(dict.TransactionKinds)},
	} {
		for i, c := range step.codes {
			if err := exec(step.table+" ("+step.col+", name, sort_order) VALUES (?, ?, ?)",
				c, name(shared.LookupTable(step.table), c), i+1); err != nil {
				return err
			}
		}
	}
	// виды контрагентов: значение = название на языке БД; порядок показа не хранится (список по алфавиту)
	for _, c := range dict.CounterpartyKinds {
		if err := exec("counterparty_kinds (kind) VALUES (?)", name(shared.TableCounterpartyKinds, c)); err != nil {
			return err
		}
	}
	for i, r := range dict.OperationTypes {
		if err := exec("operation_types (operation_type, name, kind, sort_order) VALUES (?, ?, ?, ?)",
			string(r.Type), name(shared.TableOperationTypes, string(r.Type)), string(r.Kind), i+1); err != nil {
			return err
		}
	}
	for i, c := range dict.PeriodStatuses {
		if err := exec("period_statuses (status, name, sort_order) VALUES (?, ?, ?)",
			string(c), name(shared.TablePeriodStatuses, string(c)), i+1); err != nil {
			return err
		}
	}
	for i, c := range dict.SettingValueTypes {
		if err := exec("setting_value_types (value_type, name, sort_order) VALUES (?, ?, ?)",
			string(c), name(shared.TableSettingValueTypes, string(c)), i+1); err != nil {
			return err
		}
	}
	for i, r := range dict.SettingKeys {
		ro := 0
		if r.ReadOnly {
			ro = 1
		}
		if err := exec("setting_keys (key, name, value_type, default_value, is_readonly, sort_order) VALUES (?, ?, ?, ?, ?, ?)",
			string(r.Key), name(shared.TableSettingKeys, string(r.Key)), string(r.ValueType), r.Default, ro, i+1); err != nil {
			return err
		}
	}
	if err := exec("settings (key, value, updated_at) VALUES (?, ?, 0)", string(shared.SettingAccountSeparator), ":"); err != nil {
		return err
	}
	for _, r := range dict.SystemAccounts {
		g := 0
		if r.IsGroup {
			g = 1
		}
		if err := exec("system_account_codes (code, name, role, type, is_group) VALUES (?, ?, ?, ?, ?)",
			string(r.Code), name(shared.TableSystemAccountCodes, string(r.Code)), string(r.Role), string(r.Type), g); err != nil {
			return err
		}
	}
	return seedPurposes(ctx, q, txt, exec)
}

func seedPurposes(_ context.Context, _ dbtx, txt datatext.Set, exec func(string, ...any) error) error {
	for i, p := range dict.Purposes {
		var groupCode, groupName *string
		itemCode, itemName := txt.DebtCode, "{name} ({commodity_code})"
		if p.HasGroup {
			gc, gn := txt.WarehouseCode, "{name}"
			groupCode, groupName = &gc, &gn
			itemCode, itemName = "{commodity_code}", "{commodity_name}"
		}
		if err := exec(`account_purpose_kinds (purpose_kind, name, ref_table, parent_system_code, item_role, item_type,
			group_code_template, group_name_template, item_code_template, item_name_template, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(p.Kind), txt.Names[dict.Key(shared.TableAccountPurposeKinds, string(p.Kind))], string(p.RefTable),
			string(p.ParentSystemCode), string(p.ItemRole), string(p.ItemType), groupCode, groupName, itemCode, itemName, i+1); err != nil {
			return err
		}
	}
	return nil
}

// roleIndexInType — номер роли внутри её типа (1..): у type≠asset нумерация начинается с 1.
func roleIndexInType(r dict.AccountRole) int {
	n := 0
	for _, x := range dict.AccountRoles {
		if x.Role == shared.RoleGroup {
			continue
		}
		if x.Type == r.Type {
			n++
		}
		if x == r {
			return n
		}
	}
	return n
}

func toStrings[T ~string](in []T) []string {
	res := make([]string, len(in))
	for i, v := range in {
		res[i] = string(v)
	}
	return res
}
