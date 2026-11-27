package ledger

import "fmt"

// Пути полей и ключ перевода нарушений начального взноса нового вклада (открытие и пополнение вместе с договором).
const (
	FieldContractDepositStart        = "deposit_start"
	FieldContractDepositStartAmount  = "deposit_start.amount"
	FieldContractDepositStartAccount = "deposit_start.account_id"
	// KeyContractDepositStartKind - начальный взнос задан у договора не вида «Банковский вклад».
	KeyContractDepositStartKind = "error.contract_deposit_start_kind"
)

// ContractDepositStartInput - начальный взнос нового вклада: вместе с договором создаются и проводятся открытие и
// пополнение на дату начала договора. Amount - сумма пополнения (больше нуля), AccountID - счет списания (обязателен),
// Note - примечание пополнения.
type ContractDepositStartInput struct {
	Amount    Amount
	AccountID AccountID
	Note      string
}

// ContractDepositStartViolations проверяет начальный взнос s договора вида kind без БД: взнос бывает только у вклада
// (у пустого вида нарушение вида уже есть), сумма больше нуля, счет списания выбран. Счет по БД проверяет слой БД.
func ContractDepositStartViolations(kind ContractKindID, s ContractDepositStartInput) []Violation {
	if kind == "" {
		return nil
	}
	if kind != ContractKindDeposit {
		return []Violation{contractViolation(FieldContractDepositStart, KeyContractDepositStartKind,
			fmt.Sprintf("initial deposit is not allowed for contract kind %q", kind), map[string]string{FieldContractKind: string(kind)})}
	}
	var vs []Violation
	if s.Amount <= 0 {
		vs = append(vs, contractViolation(FieldContractDepositStartAmount, KeyContractAmountInvalid,
			fmt.Sprintf("initial deposit amount %d must be positive", s.Amount), nil))
	}
	if s.AccountID == 0 {
		vs = append(vs, contractViolation(FieldContractDepositStartAccount, KeyContractAccountRequired,
			"initial deposit top-up account is required", nil))
	}
	return vs
}

// depositStartFields - поля операций начального взноса и соответствующие им поля запроса создания договора.
var depositStartFields = map[string]string{
	FieldContractAmount:   FieldContractDepositStartAmount,
	FieldContractAccount:  FieldContractDepositStartAccount,
	FieldContractDateTime: FieldContractDateStart,
	FieldContractID:       FieldContractDepositStart,
}

// DepositStartViolations переносит нарушения создания и проведения операций начального взноса (открытия и
// пополнения) на поля запроса создания договора: сумма и счет - в deposit_start.*, момент - в дату начала договора,
// операция в целом - в deposit_start. Нарушения полей договора остаются как есть. vs не изменяется.
func DepositStartViolations(vs []Violation) []Violation {
	res := make([]Violation, len(vs))
	for i, v := range vs {
		if f, ok := depositStartFields[v.Field]; ok {
			v.Field = f
		}
		res[i] = v
	}
	return res
}
