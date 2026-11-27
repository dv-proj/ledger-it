package ledger

import (
	"reflect"
	"testing"
)

// fieldKeys возвращает нарушения в виде "поле=ключ".
func fieldKeys(vs []Violation) []string {
	var res []string
	for _, v := range vs {
		res = append(res, v.Field+"="+v.Key)
	}
	return res
}

// Начальный взнос: только у вклада, сумма больше нуля, счет списания выбран.
func TestContractDepositStartViolations(t *testing.T) {
	ok := ContractDepositStartInput{Amount: 100, AccountID: 1}
	cases := map[string]struct {
		kind ContractKindID
		in   ContractDepositStartInput
		want []string
	}{
		"valid":      {ContractKindDeposit, ok, nil},
		"no kind":    {"", ok, nil},
		"work":       {ContractKindWork, ok, []string{FieldContractDepositStart + "=" + KeyContractDepositStartKind}},
		"zero":       {ContractKindDeposit, ContractDepositStartInput{AccountID: 1}, []string{FieldContractDepositStartAmount + "=" + KeyContractAmountInvalid}},
		"negative":   {ContractKindDeposit, ContractDepositStartInput{Amount: -1, AccountID: 1}, []string{FieldContractDepositStartAmount + "=" + KeyContractAmountInvalid}},
		"no account": {ContractKindDeposit, ContractDepositStartInput{Amount: 1}, []string{FieldContractDepositStartAccount + "=" + KeyContractAccountRequired}},
	}
	for name, c := range cases {
		if got := fieldKeys(ContractDepositStartViolations(c.kind, c.in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: violations = %v, want %v", name, got, c.want)
		}
	}
}

// Нарушения операций начального взноса переносятся на поля запроса; поля договора не меняются.
func TestDepositStartViolations(t *testing.T) {
	in := []Violation{ContractAmountInvalid(0), ContractAccountRequired(), ContractDateInvalid(FieldContractDateTime, 1),
		ContractDepositBalanceNegative(-1), ContractDatesOrder()}
	got := fieldKeys(DepositStartViolations(in))
	want := []string{FieldContractDepositStartAmount + "=" + KeyContractAmountInvalid,
		FieldContractDepositStartAccount + "=" + KeyContractAccountRequired, FieldContractDateStart + "=" + KeyContractDateInvalid,
		FieldContractDepositStart + "=" + KeyContractDepositBalanceNegative, FieldContractDateEnd + "=" + KeyContractDatesOrder}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
	if in[0].Field != FieldContractAmount {
		t.Error("input violations changed")
	}
}
