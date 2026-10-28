package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// chartItem — строка плана счетов по умолчанию (domain/chart/README.md); родители идут раньше детей. Тексты — в datatext.
type chartItem struct {
	full   shared.FullCode
	typ    shared.AccountType
	group  bool
	system shared.SystemAccountCode // "" = без привязки
}

// leafRole — роль листа по типу счёта.
func leafRole(t shared.AccountType) shared.AccountRole {
	switch t {
	case shared.TypeIncome:
		return shared.RoleIncome
	case shared.TypeExpense:
		return shared.RoleExpense
	}
	return shared.RoleEquity
}

var defaultChart = []chartItem{
	{"ASSET", shared.TypeAsset, true, ""},
	{"ASSET|DEPOSITS", shared.TypeAsset, true, shared.SysGroupDeposits},
	{"ASSET|INVENTORY", shared.TypeAsset, true, shared.SysGroupInventory},
	{"ASSET|MONEY", shared.TypeAsset, true, shared.SysGroupMoney},
	{"ASSET|RECEIVABLE", shared.TypeAsset, true, shared.SysGroupReceivable},
	{"EQUITY", shared.TypeEquity, true, ""},
	{"EQUITY|OPENING", shared.TypeEquity, false, shared.SysOpeningEquity},
	{"EQUITY|RETAINED", shared.TypeEquity, false, shared.SysRetainedEarnings},
	{"EXPENSE", shared.TypeExpense, true, shared.SysGroupExpense},
	{"EXPENSE|BAD_DEBT", shared.TypeExpense, false, shared.SysBadDebtExpense},
	{"EXPENSE|CONSUMPTION", shared.TypeExpense, true, ""},
	{"EXPENSE|CONSUMPTION|FOOD", shared.TypeExpense, false, shared.SysConsumptionDefaultExpense},
	{"EXPENSE|FEES", shared.TypeExpense, false, shared.SysBankFeeExpense},
	{"EXPENSE|FX_LOSS", shared.TypeExpense, false, shared.SysFxLoss},
	{"EXPENSE|LOAN_INTEREST", shared.TypeExpense, false, shared.SysLoanInterestExpense},
	{"EXPENSE|REVAL_LOSS", shared.TypeExpense, false, shared.SysRevaluationLoss},
	{"EXPENSE|SALE_LOSS", shared.TypeExpense, false, shared.SysAssetSaleLoss},
	{"EXPENSE|SHORTAGE", shared.TypeExpense, false, shared.SysInventoryShortage},
	{"EXPENSE|TAXES", shared.TypeExpense, false, shared.SysTaxExpense},
	{"INCOME", shared.TypeIncome, true, shared.SysGroupIncome},
	{"INCOME|FORGIVEN", shared.TypeIncome, false, shared.SysDebtForgivenIncome},
	{"INCOME|FX_GAIN", shared.TypeIncome, false, shared.SysFxGain},
	{"INCOME|INTEREST", shared.TypeIncome, false, shared.SysInterestIncome},
	{"INCOME|OTHER", shared.TypeIncome, false, shared.SysOtherIncome},
	{"INCOME|REVAL_GAIN", shared.TypeIncome, false, shared.SysRevaluationGain},
	{"INCOME|SALARY", shared.TypeIncome, false, shared.SysSalaryIncome},
	{"INCOME|SALE_GAIN", shared.TypeIncome, false, shared.SysAssetSaleGain},
	{"INCOME|SURPLUS", shared.TypeIncome, false, shared.SysInventorySurplus},
	{"LIAB", shared.TypeLiability, true, ""},
	{"LIAB|LOANS", shared.TypeLiability, true, shared.SysGroupLoans},
	{"LIAB|PAYABLE", shared.TypeLiability, true, shared.SysGroupPayable},
}

// createDefaultChart создаёт план счетов по умолчанию и привязывает системные счета.
func createDefaultChart(ctx context.Context, r app.Repositories, base shared.CommodityID, sep shared.Separator, now shared.DateTime,
	txt datatext.Set) error {
	tree := chart.NewAccountTree(r.Accounts())
	sys := chart.NewSystemAccounts(r.Accounts(), r.SystemAccounts())
	ids := map[shared.FullCode]shared.AccountID{}
	for _, it := range defaultChart {
		p := chart.NewAccountParams{
			ParentID: ids[it.full.Parent()], Code: shared.Code(txt.ChartCode(string(it.full))), Name: shared.Name(txt.Chart[string(it.full)].Name),
			Note: shared.Note(txt.Chart[string(it.full)].Note), Type: it.typ, IsGroup: it.group,
			Role: shared.RoleGroup, Separator: sep, Now: now,
		}
		if !it.group {
			p.Role, p.CommodityID = leafRole(it.typ), base
		}
		a, err := chart.NewAccount(p)
		if err != nil {
			return err
		}
		if err := tree.Insert(ctx, a); err != nil {
			return err
		}
		ids[it.full] = a.ID()
		if it.system != "" {
			if _, err := sys.Bind(ctx, it.system, a.ID()); err != nil {
				return err
			}
		}
	}
	return nil
}

// autoAccounts создаёт сервис автосчетов с примечаниями на языке данных БД.
func autoAccounts(r app.Repositories, st *settings.Settings, now shared.DateTime) *chart.AutoAccounts {
	txt := datatext.For(string(st.Language()))
	return chart.NewAutoAccounts(app.Deps(r), st.Separator(), now).WithNotes(func(kind shared.PurposeKind, group bool) shared.Note {
		switch {
		case kind == shared.PurposeWarehouse && group:
			return shared.Note(txt.WarehouseGroup)
		case kind == shared.PurposeWarehouse:
			return shared.Note(txt.WarehouseItem)
		case kind == shared.PurposeDebtor:
			return shared.Note(txt.Debtor)
		}
		return shared.Note(txt.Creditor)
	})
}
