package sqlite

import (
	"context"
	"database/sql"
	"sort"
	"strings"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// lookupSpec описывает справочную таблицу: колонка ключа, наличие sort_order и дополнительные колонки.
type lookupSpec struct {
	key       string
	hasSort   bool
	extraCols []string
}

var lookupSpecs = map[shared.LookupTable]lookupSpec{
	shared.TableAccountTypes:        {"type", true, []string{"normal_sign"}},
	shared.TableAccountRoles:        {"role", true, []string{"type"}},
	shared.TableAccountPurposeKinds: {"purpose_kind", true, []string{"ref_table", "parent_system_code", "item_role", "item_type", "group_code_template", "group_name_template", "item_code_template", "item_name_template"}},
	shared.TableCommodityKinds:      {"kind", true, nil},
	shared.TableCounterpartyKinds:   {"kind", false, nil}, // редактируемый: одно значение, по алфавиту
	shared.TableTransactionKinds:    {"kind", true, nil},
	shared.TableOperationTypes:      {"operation_type", true, []string{"kind"}},
	shared.TablePeriodStatuses:      {"status", true, nil},
	shared.TableSystemAccountCodes:  {"code", false, []string{"role", "type", "is_group"}},
	shared.TableSettingKeys:         {"key", true, []string{"value_type", "default_value", "is_readonly"}},
	shared.TableSettingValueTypes:   {"value_type", true, nil},
}

type lookupRepo struct{ q dbtx }

func (r lookupRepo) List(ctx context.Context, table shared.LookupTable) ([]app.KindItem, error) {
	spec, ok := lookupSpecs[table]
	if !ok {
		return nil, shared.Validation("table", "unknown dictionary table "+string(table))
	}
	sortCol, order := "0", "rowid"
	if spec.hasSort {
		sortCol, order = "sort_order", "sort_order, rowid"
	}
	nameCol := "name"
	if table == shared.TableCounterpartyKinds {
		nameCol = spec.key // у видов контрагентов одно значение: код = наименование
	}
	cols := []string{"CAST(" + spec.key + " AS TEXT)", nameCol, sortCol}
	for _, c := range spec.extraCols {
		cols = append(cols, "CAST("+c+" AS TEXT)")
	}
	rows, err := r.q.QueryContext(ctx, "SELECT "+strings.Join(cols, ", ")+" FROM "+string(table)+" ORDER BY "+order)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	var res []app.KindItem
	for rows.Next() {
		var key, name string
		var sort int32
		extra := make([]sql.NullString, len(spec.extraCols))
		dest := []any{&key, &name, &sort}
		for i := range extra {
			dest = append(dest, &extra[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		it := app.KindItem{Code: app.LookupKey(key), Name: shared.Name(name), SortOrder: sort}
		if len(extra) > 0 {
			it.Extra = make(map[string]string, len(extra))
			for i, c := range spec.extraCols {
				it.Extra[c] = extra[i].String
			}
		}
		res = append(res, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if table == shared.TableCounterpartyKinds {
		sort.SliceStable(res, func(i, j int) bool {
			return strings.ToLower(string(res[i].Name)) < strings.ToLower(string(res[j].Name))
		})
	}
	return res, nil
}
