package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// chartItem — строка плана счетов по умолчанию (ТЗ §7.10); родители идут раньше детей.
type chartItem struct {
	full   shared.FullCode
	name   shared.Name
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
	{"ASSET", "Активы", shared.TypeAsset, true, ""},
	{"ASSET|DEPOSITS", "Вклады и инвестиции", shared.TypeAsset, true, shared.SysGroupDeposits},
	{"ASSET|INVENTORY", "Имущество и запасы", shared.TypeAsset, true, shared.SysGroupInventory},
	{"ASSET|MONEY", "Деньги", shared.TypeAsset, true, shared.SysGroupMoney},
	{"ASSET|RECEIVABLE", "Мне должны", shared.TypeAsset, true, shared.SysGroupReceivable},
	{"EQUITY", "Капитал", shared.TypeEquity, true, ""},
	{"EQUITY|OPENING", "Начальные остатки", shared.TypeEquity, false, shared.SysOpeningEquity},
	{"EQUITY|RETAINED", "Нераспределённый результат", shared.TypeEquity, false, shared.SysRetainedEarnings},
	{"EXPENSE", "Расходы", shared.TypeExpense, true, shared.SysGroupExpense},
	{"EXPENSE|BAD_DEBT", "Безнадёжные долги", shared.TypeExpense, false, shared.SysBadDebtExpense},
	{"EXPENSE|CONSUMPTION", "Потребление", shared.TypeExpense, true, ""},
	{"EXPENSE|CONSUMPTION|FOOD", "Продукты", shared.TypeExpense, false, shared.SysConsumptionDefaultExpense},
	{"EXPENSE|FEES", "Комиссии", shared.TypeExpense, false, shared.SysBankFeeExpense},
	{"EXPENSE|FX_LOSS", "Курсовые разницы (расход)", shared.TypeExpense, false, shared.SysFxLoss},
	{"EXPENSE|LOAN_INTEREST", "Проценты по кредитам", shared.TypeExpense, false, shared.SysLoanInterestExpense},
	{"EXPENSE|REVAL_LOSS", "Уценка имущества", shared.TypeExpense, false, shared.SysRevaluationLoss},
	{"EXPENSE|SALE_LOSS", "Продажа имущества (убыток)", shared.TypeExpense, false, shared.SysAssetSaleLoss},
	{"EXPENSE|SHORTAGE", "Недостачи", shared.TypeExpense, false, shared.SysInventoryShortage},
	{"EXPENSE|TAXES", "Налоги", shared.TypeExpense, false, shared.SysTaxExpense},
	{"INCOME", "Доходы", shared.TypeIncome, true, shared.SysGroupIncome},
	{"INCOME|FORGIVEN", "Прощённые долги", shared.TypeIncome, false, shared.SysDebtForgivenIncome},
	{"INCOME|FX_GAIN", "Курсовые разницы (доход)", shared.TypeIncome, false, shared.SysFxGain},
	{"INCOME|INTEREST", "Проценты по вкладам", shared.TypeIncome, false, shared.SysInterestIncome},
	{"INCOME|OTHER", "Прочие доходы", shared.TypeIncome, false, shared.SysOtherIncome},
	{"INCOME|REVAL_GAIN", "Дооценка имущества", shared.TypeIncome, false, shared.SysRevaluationGain},
	{"INCOME|SALARY", "Зарплата", shared.TypeIncome, false, shared.SysSalaryIncome},
	{"INCOME|SALE_GAIN", "Продажа имущества (прибыль)", shared.TypeIncome, false, shared.SysAssetSaleGain},
	{"INCOME|SURPLUS", "Излишки", shared.TypeIncome, false, shared.SysInventorySurplus},
	{"LIAB", "Обязательства", shared.TypeLiability, true, ""},
	{"LIAB|LOANS", "Кредиты", shared.TypeLiability, true, shared.SysGroupLoans},
	{"LIAB|PAYABLE", "Я должен", shared.TypeLiability, true, shared.SysGroupPayable},
}

// createDefaultChart создаёт план счетов по умолчанию и привязывает системные счета.
func createDefaultChart(ctx context.Context, r app.Repositories, base shared.CommodityID, sep shared.Separator, now shared.DateTime) error {
	tree := chart.NewAccountTree(r.Accounts())
	sys := chart.NewSystemAccounts(r.Accounts(), r.SystemAccounts())
	ids := map[shared.FullCode]shared.AccountID{}
	for _, it := range defaultChart {
		p := chart.NewAccountParams{
			ParentID: ids[it.full.Parent()], Code: it.full.Last(), Name: it.name, Type: it.typ, IsGroup: it.group,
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
