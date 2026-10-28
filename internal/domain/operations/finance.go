package operations

import (
	"slices"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Общие проверки и помощники построителей финансовых операций (этап 4).

// moneyRoles — роли счетов, на которых лежат деньги (в т.ч. вклады и брокерские счета).
var moneyRoles = []shared.AccountRole{shared.RoleCash, shared.RoleBank, shared.RoleDeposit, shared.RoleInvestment}

// cashRoles — наличные и банковские счета.
var cashRoles = []shared.AccountRole{shared.RoleCash, shared.RoleBank}

func positive(field string, q shared.Quantity) error {
	if q <= 0 {
		return shared.Validation(field, field+" must be greater than zero").Reason("MUST_BE_POSITIVE")
	}
	return nil
}

func nonNegative(field string, q shared.Quantity) error {
	if q < 0 {
		return shared.Validation(field, field+" must not be negative").Reason("NOT_NEGATIVE")
	}
	return nil
}

// roleIn проверяет роль счёта.
func roleIn(field string, a Account, roles ...shared.AccountRole) error {
	if a.ID == 0 {
		return shared.Validation(field, field+" is required").Reason("REQUIRED")
	}
	if !slices.Contains(roles, a.Role) {
		return shared.Validation(field, "unsupported account role").Reason("UNSUPPORTED_ROLE").With("role", string(a.Role)).With("account_id", int64(a.ID))
	}
	return nil
}

// sameCommodity требует одну commodity у двух счетов.
func sameCommodity(field string, a, b Account) error {
	if a.CommodityID != b.CommodityID {
		return shared.NewError(shared.NameCommodityMismatch, "accounts must have the same commodity").Reason("SAME_COMMODITY_REQUIRED").With("field", field).
			With("account_id", int64(a.ID))
	}
	return nil
}

// override возвращает счёт-замену (ID ≠ 0, проверяется тип) или системный счёт по умолчанию.
func (e Env) override(field string, over Account, def shared.SystemAccountCode, typ shared.AccountType) (shared.AccountID, error) {
	if over.ID == 0 {
		return e.System(def)
	}
	if over.Type != typ {
		return 0, shared.Validation(field, "account must be of type "+string(typ)).Reason("ACCOUNT_WRONG_TYPE").With("type", string(typ)).With("account_id", int64(over.ID))
	}
	return over.ID, nil
}

func sumQty(qs ...shared.Quantity) (shared.Quantity, error) {
	var s shared.Quantity
	for _, q := range qs {
		var err error
		if s, err = s.Add(q); err != nil {
			return 0, err
		}
	}
	return s, nil
}

func neg(q shared.Quantity) (shared.Quantity, error) { return q.Neg() }

// lines накапливает строки черновика и возвращает номер добавленной строки (с 1).
type lines struct{ ls []ledger.Line }

func (b *lines) add(l ledger.Line) shared.LineNo {
	b.ls = append(b.ls, l)
	return shared.LineNo(len(b.ls)) //nolint:gosec // число строк операции мало
}

// out — списание amount со счёта (по средней себестоимости).
func (b *lines) out(acc shared.AccountID, amount shared.Quantity) (shared.LineNo, error) {
	n, err := neg(amount)
	if err != nil {
		return 0, err
	}
	return b.add(ledger.Line{AccountID: acc, Qty: n}), nil
}

// baseAmount — строка расхода на сумму q в базовой валюте, заданная через value: на счёт расхода в базовой валюте
// движок ставит qty = value, на счёт в иностранной валюте не принимает (NON_BASE_QTY_REQUIRED).
func (b *lines) baseAmount(acc shared.AccountID, q shared.Quantity) {
	v := shared.AmountOfBase(q)
	b.add(ledger.Line{AccountID: acc, Value: &v})
}

// carry — строка с переносом стоимости из строки src.
func (b *lines) carry(acc shared.AccountID, qty shared.Quantity, src shared.LineNo) {
	b.add(ledger.Line{AccountID: acc, Qty: qty, CarryFromLine: src})
}

func balanceFx(d *ledger.Draft) { d.BalanceTo, d.BalanceToLoss = shared.SysFxGain, shared.SysFxLoss }
