package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Dictionary реализует ledgerv1.DictionaryServiceServer.
type Dictionary struct {
	cmd *commands.Catalog
	qry *queries.Catalog
	sys *queries.System
}

var _ ledgerv1.DictionaryServiceServer = (*Dictionary)(nil)

// NewDictionary создаёт адаптер DictionaryService.
func NewDictionary(cmd *commands.Catalog, qry *queries.Catalog, sys *queries.System) *Dictionary {
	return &Dictionary{cmd, qry, sys}
}

// ListKinds возвращает строки справочной таблицы перечислений.
func (d *Dictionary) ListKinds(ctx context.Context, req *ledgerv1.ListKindsRequest) (*ledgerv1.ListKindsResponse, error) {
	items, err := d.sys.ListKinds(ctx, shared.LookupTable(req.GetTable()))
	return call(items, err, func(is []app.KindItem) *ledgerv1.ListKindsResponse {
		return &ledgerv1.ListKindsResponse{Items: mapSlice(is, func(i app.KindItem) *ledgerv1.KindItem {
			return &ledgerv1.KindItem{Code: string(i.Code), Name: string(i.Name), SortOrder: i.SortOrder, Extra: i.Extra}
		})}
	})
}

// ---- commodities ----

// CreateCommodity создаёт единицу учёта.
func (d *Dictionary) CreateCommodity(ctx context.Context, req *ledgerv1.CreateCommodityRequest) (*ledgerv1.Commodity, error) {
	code, err := codeOf(req.GetCode())
	if err != nil {
		return nil, mapErr(err)
	}
	scale, err := scaleOf(req.GetScale())
	if err != nil {
		return nil, mapErr(err)
	}
	acc, err := id[shared.AccountID]("default_expense_account_id", req.GetDefaultExpenseAccountId())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.cmd.CreateCommodity(ctx, catalog.NewCommodityParams{Code: code, Name: shared.Name(req.GetName()),
		Kind: shared.CommodityKind(req.GetKind()), Unit: shared.Unit(req.GetUnit()), Scale: scale,
		DefaultExpenseAccountID: acc, Note: shared.Note(req.GetNote())})
	return call(s, err, commodityMsg)
}

// UpdateCommodity меняет единицу учёта.
func (d *Dictionary) UpdateCommodity(ctx context.Context, req *ledgerv1.UpdateCommodityRequest) (*ledgerv1.UpdateCommodityResponse, error) {
	cid, err := id[shared.CommodityID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	p := catalog.CommodityPatch{}
	if p.Code, err = opt(req.Code, codeOf); err != nil {
		return nil, mapErr(err)
	}
	if p.Scale, err = opt(req.Scale, scaleOf); err != nil {
		return nil, mapErr(err)
	}
	if p.DefaultExpenseAccountID, err = opt(req.DefaultExpenseAccountId, func(v int64) (shared.AccountID, error) {
		return id[shared.AccountID]("default_expense_account_id", v)
	}); err != nil {
		return nil, mapErr(err)
	}
	p.Name, p.Kind, p.Unit, p.Note = cast[shared.Name](req.Name), cast[shared.CommodityKind](req.Kind), cast[shared.Unit](req.Unit), cast[shared.Note](req.Note)
	p.Active = req.IsActive
	s, regen, err := d.cmd.UpdateCommodity(ctx, cid, p)
	if err != nil {
		return nil, mapErr(err)
	}
	return &ledgerv1.UpdateCommodityResponse{Commodity: commodityMsg(s), RegeneratedAccounts: regeneratedMsgs(regen)}, nil
}

// cast приводит необязательную строку запроса к доменному типу.
func cast[T ~string](p *string) *T {
	if p == nil {
		return nil
	}
	v := T(*p)
	return &v
}

// GetCommodity возвращает единицу учёта по id или code.
func (d *Dictionary) GetCommodity(ctx context.Context, req *ledgerv1.GetCommodityRequest) (*ledgerv1.Commodity, error) {
	cid, err := id[shared.CommodityID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.qry.GetCommodity(ctx, cid, shared.Code(req.GetCode()))
	return call(s, err, commodityMsg)
}

// ListCommodities возвращает единицы учёта по фильтру.
func (d *Dictionary) ListCommodities(ctx context.Context, req *ledgerv1.ListCommoditiesRequest) (*ledgerv1.ListCommoditiesResponse, error) {
	items, err := d.qry.ListCommodities(ctx, catalog.CommodityFilter{Kind: shared.CommodityKind(req.GetKind()), Query: req.GetQuery(), ActiveOnly: req.GetActiveOnly()})
	return call(items, err, func(is []catalog.CommoditySnapshot) *ledgerv1.ListCommoditiesResponse {
		return &ledgerv1.ListCommoditiesResponse{Items: mapSlice(is, commodityMsg)}
	})
}

// ---- warehouses ----

// CreateWarehouse создаёт склад.
func (d *Dictionary) CreateWarehouse(ctx context.Context, req *ledgerv1.CreateWarehouseRequest) (*ledgerv1.Warehouse, error) {
	code, err := codeOf(req.GetCode())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.cmd.CreateWarehouse(ctx, code, shared.Name(req.GetName()), shared.Note(req.GetNote()))
	return call(s, err, warehouseMsg)
}

// UpdateWarehouse меняет склад.
func (d *Dictionary) UpdateWarehouse(ctx context.Context, req *ledgerv1.UpdateWarehouseRequest) (*ledgerv1.UpdateWarehouseResponse, error) {
	wid, err := id[shared.WarehouseID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	p := catalog.WarehousePatch{Name: cast[shared.Name](req.Name), Note: cast[shared.Note](req.Note), Active: req.IsActive}
	if p.Code, err = opt(req.Code, codeOf); err != nil {
		return nil, mapErr(err)
	}
	s, regen, err := d.cmd.UpdateWarehouse(ctx, wid, p)
	if err != nil {
		return nil, mapErr(err)
	}
	return &ledgerv1.UpdateWarehouseResponse{Warehouse: warehouseMsg(s), RegeneratedAccounts: regeneratedMsgs(regen)}, nil
}

// GetWarehouse возвращает склад по id или code.
func (d *Dictionary) GetWarehouse(ctx context.Context, req *ledgerv1.GetWarehouseRequest) (*ledgerv1.Warehouse, error) {
	wid, err := id[shared.WarehouseID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.qry.GetWarehouse(ctx, wid, shared.Code(req.GetCode()))
	return call(s, err, warehouseMsg)
}

// ListWarehouses возвращает склады по фильтру.
func (d *Dictionary) ListWarehouses(ctx context.Context, req *ledgerv1.ListWarehousesRequest) (*ledgerv1.ListWarehousesResponse, error) {
	items, err := d.qry.ListWarehouses(ctx, catalog.WarehouseFilter{Query: req.GetQuery(), ActiveOnly: req.GetActiveOnly()})
	return call(items, err, func(is []catalog.WarehouseSnapshot) *ledgerv1.ListWarehousesResponse {
		return &ledgerv1.ListWarehousesResponse{Items: mapSlice(is, warehouseMsg)}
	})
}

// ---- counterparties ----

// CreateCounterparty создаёт контрагента.
func (d *Dictionary) CreateCounterparty(ctx context.Context, req *ledgerv1.CreateCounterpartyRequest) (*ledgerv1.Counterparty, error) {
	code, err := codeOf(req.GetCode())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.cmd.CreateCounterparty(ctx, code, shared.Name(req.GetName()), shared.CounterpartyKind(req.GetKind()), shared.Note(req.GetNote()))
	return call(s, err, counterpartyMsg)
}

// UpdateCounterparty меняет контрагента.
func (d *Dictionary) UpdateCounterparty(ctx context.Context, req *ledgerv1.UpdateCounterpartyRequest) (*ledgerv1.UpdateCounterpartyResponse, error) {
	cid, err := id[shared.CounterpartyID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	p := catalog.CounterpartyPatch{Name: cast[shared.Name](req.Name), Kind: cast[shared.CounterpartyKind](req.Kind),
		Note: cast[shared.Note](req.Note), Active: req.IsActive}
	if p.Code, err = opt(req.Code, codeOf); err != nil {
		return nil, mapErr(err)
	}
	s, regen, err := d.cmd.UpdateCounterparty(ctx, cid, p)
	if err != nil {
		return nil, mapErr(err)
	}
	return &ledgerv1.UpdateCounterpartyResponse{Counterparty: counterpartyMsg(s), RegeneratedAccounts: regeneratedMsgs(regen)}, nil
}

// GetCounterparty возвращает контрагента по id или code.
func (d *Dictionary) GetCounterparty(ctx context.Context, req *ledgerv1.GetCounterpartyRequest) (*ledgerv1.Counterparty, error) {
	cid, err := id[shared.CounterpartyID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.qry.GetCounterparty(ctx, cid, shared.Code(req.GetCode()))
	return call(s, err, counterpartyMsg)
}

// ListCounterparties возвращает контрагентов по фильтру.
func (d *Dictionary) ListCounterparties(ctx context.Context, req *ledgerv1.ListCounterpartiesRequest) (*ledgerv1.ListCounterpartiesResponse, error) {
	items, err := d.qry.ListCounterparties(ctx, catalog.CounterpartyFilter{Kind: shared.CounterpartyKind(req.GetKind()), Query: req.GetQuery(), ActiveOnly: req.GetActiveOnly()})
	return call(items, err, func(is []catalog.CounterpartySnapshot) *ledgerv1.ListCounterpartiesResponse {
		return &ledgerv1.ListCounterpartiesResponse{Items: mapSlice(is, counterpartyMsg)}
	})
}

// ---- counterparty kinds ----

func kindItemMsg(k catalog.CounterpartyKindSnapshot) *ledgerv1.KindItem {
	return &ledgerv1.KindItem{Code: string(k.Code), Name: string(k.Name)}
}

// CreateCounterpartyKind создаёт вид контрагента.
func (d *Dictionary) CreateCounterpartyKind(ctx context.Context, req *ledgerv1.CreateCounterpartyKindRequest) (*ledgerv1.KindItem, error) {
	code, err := codeOf(req.GetCode())
	if err != nil {
		return nil, mapErr(err)
	}
	s, err := d.cmd.CreateCounterpartyKind(ctx, code, shared.Name(req.GetName()))
	return call(s, err, kindItemMsg)
}

// UpdateCounterpartyKind меняет наименование вида контрагента.
func (d *Dictionary) UpdateCounterpartyKind(ctx context.Context, req *ledgerv1.UpdateCounterpartyKindRequest) (*ledgerv1.KindItem, error) {
	s, err := d.cmd.UpdateCounterpartyKind(ctx, shared.CounterpartyKind(req.GetCode()), shared.Name(req.GetName()))
	return call(s, err, kindItemMsg)
}

// DeleteCounterpartyKind удаляет вид контрагента.
func (d *Dictionary) DeleteCounterpartyKind(ctx context.Context, req *ledgerv1.DeleteCounterpartyKindRequest) (*ledgerv1.Empty, error) {
	return call(struct{}{}, d.cmd.DeleteCounterpartyKind(ctx, shared.CounterpartyKind(req.GetCode())), func(struct{}) *ledgerv1.Empty { return &ledgerv1.Empty{} })
}
