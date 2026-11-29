package ledger

import (
	"cmp"
	"fmt"
)

// Пути полей и ключи переводов нарушений реквизитов трудового договора.
const (
	FieldContractWork              = "work"
	FieldContractWorkSalary        = "work.salary"
	FieldContractWorkIncomeAccount = "work.income_account_id"

	// KeyContractWorkSalaryInvalid - оклад не может быть отрицательным.
	KeyContractWorkSalaryInvalid = "error.contract_work_salary_invalid"
)

// ContractWork - реквизиты договора вида «Работа» (contract_work). Salary - оклад: чистая сумма в месяц («на руки») в
// минимальных единицах валюты договора, 0 - не задан; только для сведения. IncomeAccount - счет доходов по договору
// (нулевой ID - не задан): подставляется в строку выплаты с видом-начислением, если счет строки не задан.
type ContractWork struct {
	Salary        Amount
	IncomeAccount InventAccount
}

// ContractWorkInput - значения реквизитов трудового договора при сохранении: оклад (не меньше 0, 0 - не задан) и счет
// доходов (0 - не задан).
type ContractWorkInput struct {
	Salary          Amount
	IncomeAccountID AccountID
}

// PayoutLineDefaultAccount возвращает счет строки выплаты договора c, когда он не задан в строке: у начисления - счет
// доходов договора (если задан), иначе счет вида byKind; у удержания всегда счет вида.
func PayoutLineDefaultAccount(c Contract, d SalaryDirection, byKind AccountID) AccountID {
	if d == SalaryAccrual && c.Work != nil && c.Work.IncomeAccount.ID != 0 {
		return c.Work.IncomeAccount.ID
	}
	return byKind
}

// ContractWorkInputViolations проверяет реквизиты трудового договора, не требующие БД: оклад не отрицателен. Счет
// доходов проверяет слой БД.
func ContractWorkInputViolations(in ContractInput) []Violation {
	if in.Kind != ContractKindWork || in.Work == nil {
		return nil
	}
	return workTermsViolations(*in.Work)
}

// workTermsViolations проверяет оклад трудового договора.
func workTermsViolations(w ContractWorkInput) []Violation {
	if w.Salary < 0 {
		return []Violation{contractViolation(FieldContractWorkSalary, KeyContractWorkSalaryInvalid,
			fmt.Sprintf("salary %d must not be negative", w.Salary), nil)}
	}
	return nil
}

// workKindSpec - поведение вида «Работа» (см. contractKindSpec).
var workKindSpec = contractKindSpec{
	id:         ContractKindWork,
	operations: []ContractLedgerLink{{ContractKindWork, ContractOpPayout, ContractWorkPayout}},
	has:        func(c Contract) bool { return c.Work != nil },
	input: func(c Contract, in *ContractInput) {
		if w := c.Work; w != nil {
			in.Work = &ContractWorkInput{Salary: w.Salary, IncomeAccountID: w.IncomeAccount.ID}
		}
	},
	inputViolations: ContractWorkInputViolations,
	// Реквизиты работы сравниваются и у договора без блока работы (с пустыми реквизитами).
	lockTerms: func(cur Contract, in ContractInput, lock func(changed bool, field string)) {
		w := in.Work
		if w == nil {
			return
		}
		var c ContractWork
		if cur.Work != nil {
			c = *cur.Work
		}
		lock(w.Salary != c.Salary, FieldContractWorkSalary)
		lock(w.IncomeAccountID != c.IncomeAccount.ID, FieldContractWorkIncomeAccount)
	},
	withTerms: func(_ ContractInput, t ContractTermsInput, res *ContractInput) {
		if w := t.Work; w != nil {
			cp := *w
			res.Work = &cp
		}
	},
	terms: func(c Contract, t *ContractTerms) {
		if w := c.Work; w != nil {
			cp := *w
			t.Work = &cp
		}
	},
	termsInput: func(t ContractTerms, in *ContractTermsInput) {
		if w := t.Work; w != nil {
			in.Work = &ContractWorkInput{Salary: w.Salary, IncomeAccountID: w.IncomeAccount.ID}
		}
	},
	sameTerms:     func(a, b ContractTermsInput) bool { return sameBlock(a.Work, b.Work) },
	completeTerms: func(t, cur ContractTermsInput, res *ContractTermsInput) { res.Work = cmp.Or(t.Work, cur.Work) },
	termsViolations: func(_ Contract, t ContractTermsInput) []Violation {
		if w := t.Work; w != nil {
			return workTermsViolations(*w)
		}
		return nil
	},
}
