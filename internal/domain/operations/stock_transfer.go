package operations

import (
	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// StockTransferLine — перемещение товара: счёт источника, счёт получателя (автосозданный) и количество.
type StockTransferLine struct {
	From, To Account
	Qty      shared.Quantity
}

// StockTransferInput — перемещение между складами.
type StockTransferInput struct {
	Header Header
	Lines  []StockTransferLine
}

// StockTransfer — inv(from): −qty / себест.; inv(to): +qty / перенос.
func StockTransfer(_ Env, in StockTransferInput) (ledger.Draft, error) {
	if len(in.Lines) == 0 {
		return ledger.Draft{}, shared.Validation("lines", "at least one line is required").Reason("LINES_REQUIRED")
	}
	d := in.Header.Draft(shared.KindRegular, shared.OperationStockTransfer)
	var b lines
	for _, l := range in.Lines {
		if err := roleIn("lines.from", l.From, inventoryRoles...); err != nil {
			return ledger.Draft{}, err
		}
		if err := roleIn("lines.to", l.To, inventoryRoles...); err != nil {
			return ledger.Draft{}, err
		}
		if l.From.ID == l.To.ID {
			return ledger.Draft{}, shared.Validation("to_warehouse_id", "source and destination must differ").Reason("SAME_WAREHOUSE")
		}
		if err := sameCommodity("lines.to", l.From, l.To); err != nil {
			return ledger.Draft{}, err
		}
		if err := positive("lines.qty", l.Qty); err != nil {
			return ledger.Draft{}, err
		}
		n, err := b.out(l.From.ID, l.Qty)
		if err != nil {
			return ledger.Draft{}, err
		}
		b.carry(l.To.ID, l.Qty, n)
	}
	d.Lines = b.ls
	return d, nil
}
