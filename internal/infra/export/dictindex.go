package export

import (
	dx "github.com/dv-proj/ledger-it/internal/domain/export"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// dictIndex — справочники выгрузки в картах для подстановки кодов и имён (общий для CSV и ODS).
type dictIndex struct {
	accounts  map[shared.AccountID]dx.Account
	commodity map[shared.CommodityID]dx.Commodity
	cparty    map[shared.CounterpartyID]dx.Counterparty
	cpKind    map[shared.CounterpartyKindID]shared.Name
	periods   map[shared.PeriodID]dx.Period
	kinds     map[shared.LookupTable]map[dx.KindCode]shared.Name
	baseScale shared.Scale
}

func newDictIndex(d dx.Dictionaries, info dx.Info) *dictIndex {
	ix := &dictIndex{
		accounts:  make(map[shared.AccountID]dx.Account, len(d.Accounts)),
		commodity: make(map[shared.CommodityID]dx.Commodity, len(d.Commodities)),
		cparty:    make(map[shared.CounterpartyID]dx.Counterparty, len(d.Counterparties)),
		cpKind:    make(map[shared.CounterpartyKindID]shared.Name, len(d.CounterpartyKinds)),
		periods:   make(map[shared.PeriodID]dx.Period, len(d.Periods)),
		kinds:     make(map[shared.LookupTable]map[dx.KindCode]shared.Name, len(d.Kinds)),
	}
	for _, a := range d.Accounts {
		ix.accounts[a.ID] = a
	}
	for _, c := range d.Commodities {
		ix.commodity[c.ID] = c
	}
	for _, c := range d.Counterparties {
		ix.cparty[c.ID] = c
	}
	for _, k := range d.CounterpartyKinds {
		ix.cpKind[k.ID] = k.Name
	}
	for _, p := range d.Periods {
		ix.periods[p.ID] = p
	}
	for _, t := range d.Kinds {
		m := make(map[dx.KindCode]shared.Name, len(t.Items))
		for _, k := range t.Items {
			m[k.Code] = k.Name
		}
		ix.kinds[t.Table] = m
	}
	ix.baseScale = ix.commodity[info.BaseCommodityID].Scale
	return ix
}

// kindName — имя строки перечисления table по коду.
func (ix *dictIndex) kindName(table shared.LookupTable, code string) string {
	return string(ix.kinds[table][dx.KindCode(code)])
}
