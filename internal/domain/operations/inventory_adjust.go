package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// WarnNothingToAdjust — фактический остаток равен учётному: операция не создана.
const WarnNothingToAdjust shared.Warning = "NOTHING_TO_ADJUST"

// InventoryAdjustInput — инвентаризация. Delta = actual − учётный остаток (сценарий считает на дату операции);
// SurplusValue — оценка излишка (сценарий: явная, иначе рынок, иначе средняя).
type InventoryAdjustInput struct {
	Header       Header
	Inventory    Account
	Delta        shared.Quantity
	SurplusValue shared.Amount
}

// InventoryAdjust — недостача — inv −Δ / себест. ↔ inventory_shortage; излишек — inv +Δ / value ↔ inventory_surplus.
// Δ = 0 — пустой черновик.
func InventoryAdjust(env Env, in InventoryAdjustInput) (ledger.Draft, error) {
	if err := roleIn("account_id", in.Inventory, inventoryRoles...); err != nil {
		return ledger.Draft{}, err
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationInventoryAdjustment)
	var b lines
	switch {
	case in.Delta == 0:
		return d, nil
	case in.Delta < 0:
		acc, err := env.System(shared.SysInventoryShortage)
		if err != nil {
			return ledger.Draft{}, err
		}
		q, err := neg(in.Delta)
		if err != nil {
			return ledger.Draft{}, err
		}
		n, err := b.out(in.Inventory.ID, q)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(acc, 0, n)
	default:
		acc, err := env.System(shared.SysInventorySurplus)
		if err != nil {
			return ledger.Draft{}, err
		}
		v := in.SurplusValue
		n := b.add(ledger.Line{AccountID: in.Inventory.ID, Qty: in.Delta, Value: &v})
		b.carry(acc, 0, n)
	}
	d.Lines = b.ls
	return d, nil
}
