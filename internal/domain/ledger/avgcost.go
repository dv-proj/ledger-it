package ledger

import "github.com/dv-proj/ledger-it/internal/domain/shared"

// AverageCost — оценка уменьшения позиции на qty (< 0) по остатку b (правило domain/ledger/README.md): для сценариев,
// которым нужно знать себестоимость заранее (например, распределение оплаты по строкам покупки).
func AverageCost(b Balance, qty shared.Quantity) (shared.Amount, error) {
	v, _, err := averageCost(b, qty, 1)
	return v, err
}
