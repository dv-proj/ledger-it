package sqlite

import (
	"database/sql"
	"strconv"

	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

const purposeSelect = `SELECT purpose_kind, name, ref_table, parent_system_code, item_role, item_type,
	group_code_template, group_name_template, item_code_template, item_name_template FROM account_purpose_kinds`

func scanPurpose(sc interface{ Scan(...any) error }) (*chart.Purpose, error) {
	var kind, name, ref, parent, role, typ, ic, in string
	var gc, gn sql.NullString
	if err := sc.Scan(&kind, &name, &ref, &parent, &role, &typ, &gc, &gn, &ic, &in); err != nil {
		return nil, err
	}
	s := chart.PurposeSnapshot{Kind: shared.PurposeKind(kind), Name: shared.Name(name), RefTable: shared.RefTable(ref),
		ParentSystemCode: shared.SystemAccountCode(parent), ItemRole: shared.AccountRole(role), ItemType: shared.AccountType(typ),
		ItemCode: shared.TemplateText(ic), ItemName: shared.TemplateText(in)}
	if gc.Valid {
		c, n := shared.TemplateText(gc.String), shared.TemplateText(gn.String)
		s.GroupCode, s.GroupName = &c, &n
	}
	return chart.RestorePurpose(s)
}
