package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// ConsumeLine — строка списания: счёт запасов, количество (уже раскрытое для all) и счёт расхода (уже выбранный).
type ConsumeLine struct {
	Inventory Account
	Qty       shared.Quantity
	Expense   Account
	Memo      shared.Memo
}

// ConsumeInput — списание запасов в расход.
type ConsumeInput struct {
	Header Header
	Lines  []ConsumeLine
}

// Consume — inventory −qty / себест.; expense +перенос стоимости.
func Consume(_ Env, in ConsumeInput) (ledger.Draft, error) {
	if len(in.Lines) == 0 {
		return ledger.Draft{}, shared.Validation("lines", "at least one line is required").Reason("LINES_REQUIRED")
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationConsumption)
	var b lines
	for _, l := range in.Lines {
		if err := roleIn("lines.account_id", l.Inventory, inventoryRoles...); err != nil {
			return ledger.Draft{}, err
		}
		if err := positive("lines.qty", l.Qty); err != nil {
			return ledger.Draft{}, err
		}
		if err := expenseAccount("lines.expense_account_id", l.Expense); err != nil {
			return ledger.Draft{}, err
		}
		n, err := b.out(l.Inventory.ID, l.Qty)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.ls[n-1].Memo = l.Memo
		b.carry(l.Expense.ID, 0, n)
	}
	d.Lines = b.ls
	return d, nil
}
