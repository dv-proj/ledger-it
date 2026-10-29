package operations

import (
	"fmt"

	"github.com/dv-proj/ledger-it/internal/domain/ledger"
	"github.com/dv-proj/ledger-it/internal/domain/pricing"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Предупреждения переоценки.
const (
	// WarnNothingToRevalue — ни у одного счёта нет разницы: операция не создана.
	WarnNothingToRevalue shared.Warning = "NOTHING_TO_REVALUE"
	// warnNoPrice — префикс предупреждения «нет цены» для счёта: NO_PRICE:<account_id>.
	warnNoPrice = "NO_PRICE:"
)

// NoPriceWarning — предупреждение RevalueAll о счёте без цены.
func NoPriceWarning(id shared.AccountID) shared.Warning {
	return shared.Warning(fmt.Sprintf("%s%d", warnNoPrice, id))
}

// RevalueItem — счёт-кандидат переоценки с остатком на дату и ценой (или явной новой стоимостью).
type RevalueItem struct {
	Account       Account
	CommodityKind shared.CommodityKind
	Balance       ledger.Balance
	NewValue      *shared.Amount // явная новая стоимость (Revalue.new_value)
	Price         *pricing.Price // последняя цена ≤ даты; nil = нет цены
}

// resultCodes — счета дооценки/уценки: валюты → fx_gain/fx_loss, прочее → revaluation_gain/_loss.
func resultCodes(k shared.CommodityKind) (gain, loss shared.SystemAccountCode) {
	if k == shared.CommodityCurrency {
		return shared.SysFxGain, shared.SysFxLoss
	}
	return shared.SysRevaluationGain, shared.SysRevaluationLoss
}

// delta — Δ = new_value − V; новая стоимость — явная или round(Q × price.value / price.qty).
func (it RevalueItem) delta() (shared.Amount, error) {
	nv := it.NewValue
	if nv == nil {
		if it.Price == nil {
			return 0, pricing.NoPrice(it.Account.CommodityID, 0)
		}
		v, err := it.Price.ValueOf(it.Balance.Qty)
		if err != nil {
			return 0, err
		}
		nv = &v
	}
	return nv.Sub(it.Balance.Value)
}

func checkRevaluable(env Env, a Account) error {
	switch {
	case env.IsBase(a):
		return shared.Validation("account_id", "accounts in the base currency are not revalued").Reason("BASE_CURRENCY_NOT_REVALUED")
	case a.Type != shared.TypeAsset && a.Type != shared.TypeLiability:
		return shared.Validation("account_id", "only asset and liability accounts are revalued").Reason("ONLY_ASSET_LIABILITY_REVALUED")
	}
	return nil
}

// Revalue — переоценка одного счёта: строка qty 0 / Δ и строка результата в базовой валюте.
// Δ = 0 → черновик без строк. Нет цены и new_value → NO_PRICE.
func Revalue(env Env, h Header, it RevalueItem) (ledger.Draft, error) {
	if err := checkRevaluable(env, it.Account); err != nil {
		return ledger.Draft{}, err
	}
	if it.NewValue == nil && it.Price == nil {
		return ledger.Draft{}, pricing.NoPrice(it.Account.CommodityID, h.Date)
	}
	d, _, err := RevalueAll(env, h, []RevalueItem{it})
	return d, err
}

// RevalueAll — одна операция revaluation: по строке qty 0 / Δ на каждый счёт с qty ≠ 0 (или явной новой стоимостью)
// и Δ ≠ 0; счета без цены → предупреждения NO_PRICE:<id>. Результат собирается строками на системные счета
// отдельно по дооценке и уценке каждого вида (fx_gain, fx_loss, revaluation_gain, revaluation_loss).
func RevalueAll(env Env, h Header, items []RevalueItem) (ledger.Draft, []shared.Warning, error) {
	d := h.Draft(shared.KindRevaluation, shared.OperationRevaluation)
	var warns []shared.Warning
	totals := map[shared.SystemAccountCode]shared.Amount{}
	for _, it := range items {
		delta, warn, err := revalueDelta(env, it)
		if err != nil {
			return ledger.Draft{}, nil, err
		}
		if warn != nil {
			warns = append(warns, *warn)
			continue
		}
		if delta == 0 {
			continue
		}
		gain, loss := resultCodes(it.CommodityKind)
		code := gain
		if delta < 0 {
			code = loss
		}
		if totals[code], err = totals[code].Add(delta); err != nil {
			return ledger.Draft{}, nil, err
		}
		d.Lines = append(d.Lines, ledger.Line{AccountID: it.Account.ID, Value: &delta})
	}
	if len(d.Lines) == 0 {
		return d, append(warns, WarnNothingToRevalue), nil
	}
	if err := appendRevalueResults(env, &d, totals); err != nil {
		return ledger.Draft{}, nil, err
	}
	return d, warns, nil
}

// revalueDelta — Δ переоценки элемента; delta = 0 без предупреждения — элемент пропускается, warn — нет цены.
func revalueDelta(env Env, it RevalueItem) (delta shared.Amount, warn *shared.Warning, err error) {
	if err = checkRevaluable(env, it.Account); err != nil {
		return 0, nil, err
	}
	if it.NewValue == nil && it.Balance.Qty == 0 {
		return 0, nil, nil
	}
	if it.NewValue == nil && it.Price == nil {
		w := NoPriceWarning(it.Account.ID)
		return 0, &w, nil
	}
	delta, err = it.delta()
	return delta, nil, err
}

// appendRevalueResults добавляет строки результата переоценки на системные счета по итогам totals.
func appendRevalueResults(env Env, d *ledger.Draft, totals map[shared.SystemAccountCode]shared.Amount) error {
	for _, code := range []shared.SystemAccountCode{shared.SysFxGain, shared.SysFxLoss, shared.SysRevaluationGain, shared.SysRevaluationLoss} {
		t, ok := totals[code]
		if !ok {
			continue
		}
		id, err := env.System(code)
		if err != nil {
			return err
		}
		q, err := t.Neg()
		if err != nil {
			return err
		}
		d.Lines = append(d.Lines, ledger.Line{AccountID: id, Qty: shared.Quantity(q)})
	}
	return nil
}
