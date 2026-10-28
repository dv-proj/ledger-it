package jsonrpc

import (
	"context"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/app/commands"
	"github.com/dv-proj/ledger-it/internal/app/queries"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Account реализует ledgerv1.AccountServiceServer.
type Account struct {
	cmd *commands.Accounts
	qry *queries.Accounts
}

var _ ledgerv1.AccountServiceServer = (*Account)(nil)

// NewAccount создаёт адаптер AccountService.
func NewAccount(cmd *commands.Accounts, qry *queries.Accounts) *Account { return &Account{cmd, qry} }

func viewMsg(v app.AccountView) *ledgerv1.Account { return accountMsg(v) }

// Create создаёт счёт.
func (a *Account) Create(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.Account, error) {
	code, err := codeOf(req.GetCode())
	if err != nil {
		return nil, mapErr(err)
	}
	p := chart.NewAccountParams{Code: code, Name: shared.Name(req.GetName()), Type: shared.AccountType(req.GetType()),
		Role: shared.AccountRole(req.GetRole()), IsGroup: req.GetIsGroup(), PurposeKind: shared.PurposeKind(req.GetPurposeKind()),
		Note: shared.Note(req.GetNote())}
	if p.ParentID, err = id[shared.AccountID]("parent_id", req.GetParentId()); err != nil {
		return nil, mapErr(err)
	}
	if p.CommodityID, err = id[shared.CommodityID]("commodity_id", req.GetCommodityId()); err != nil {
		return nil, mapErr(err)
	}
	if p.CounterpartyID, err = id[shared.CounterpartyID]("counterparty_id", req.GetCounterpartyId()); err != nil {
		return nil, mapErr(err)
	}
	if p.WarehouseID, err = id[shared.WarehouseID]("warehouse_id", req.GetWarehouseId()); err != nil {
		return nil, mapErr(err)
	}
	if p.PurposeID, err = id[shared.PurposeID]("purpose_id", req.GetPurposeId()); err != nil {
		return nil, mapErr(err)
	}
	if p.OpenedOn, err = dateOf("opened_on", req.GetOpenedOn()); err != nil {
		return nil, mapErr(err)
	}
	v, err := a.cmd.Create(ctx, p)
	return call(v, err, viewMsg)
}

// Update меняет счёт.
func (a *Account) Update(ctx context.Context, req *ledgerv1.UpdateAccountRequest) (*ledgerv1.Account, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	u := commands.UpdateAccount{ID: aid, Name: cast[shared.Name](req.Name), Note: cast[shared.Note](req.Note),
		Type: cast[shared.AccountType](req.Type), Role: cast[shared.AccountRole](req.Role)}
	if u.Code, err = opt(req.Code, codeOf); err != nil {
		return nil, mapErr(err)
	}
	if u.CommodityID, err = opt(req.CommodityId, func(v int64) (shared.CommodityID, error) {
		return id[shared.CommodityID]("commodity_id",
			v)
	}); err != nil {
		return nil, mapErr(err)
	}
	if req.PurposeKind != nil || req.PurposeId != nil {
		if req.PurposeKind == nil || req.PurposeId == nil {
			return nil, mapErr(shared.Validation("purpose_id", "purpose_kind and purpose_id must be set together").Reason("PURPOSE_PAIR_REQUIRED"))
		}
		var pid shared.PurposeID
		pid, err = id[shared.PurposeID]("purpose_id", *req.PurposeId)
		if err != nil {
			return nil, mapErr(err)
		}
		u.Purpose = &commands.PurposeChange{Kind: shared.PurposeKind(*req.PurposeKind), ID: pid}
	}
	v, err := a.cmd.Update(ctx, u)
	return call(v, err, viewMsg)
}

// Move переносит поддерево.
func (a *Account) Move(ctx context.Context, req *ledgerv1.MoveAccountRequest) (*ledgerv1.Account, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	np, err := id[shared.AccountID]("new_parent_id", req.GetNewParentId())
	if err != nil {
		return nil, mapErr(err)
	}
	v, err := a.cmd.Move(ctx, aid, np)
	return call(v, err, viewMsg)
}

// Get возвращает счёт по id.
func (a *Account) Get(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Account, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	v, err := a.qry.Get(ctx, aid)
	return call(v, err, viewMsg)
}

// GetByFullCode ищет счёт по полному коду в любой из двух форм.
func (a *Account) GetByFullCode(ctx context.Context, req *ledgerv1.GetAccountByFullCodeRequest) (*ledgerv1.Account, error) {
	v, err := a.qry.GetByFullCode(ctx, req.GetFullCode())
	return call(v, err, viewMsg)
}

// List возвращает счета по фильтрам.
func (a *Account) List(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	f := chart.Filter{Type: shared.AccountType(req.GetType()), Role: shared.AccountRole(req.GetRole()),
		PurposeKind: shared.PurposeKind(req.GetPurposeKind()), IsAuto: req.IsAuto,
		IncludeClosed: req.GetIncludeClosed(), IncludeGroups: req.GetIncludeGroups()}
	var err error
	if f.CommodityID, err = id[shared.CommodityID]("commodity_id", req.GetCommodityId()); err != nil {
		return nil, mapErr(err)
	}
	if f.CounterpartyID, err = id[shared.CounterpartyID]("counterparty_id", req.GetCounterpartyId()); err != nil {
		return nil, mapErr(err)
	}
	if f.WarehouseID, err = id[shared.WarehouseID]("warehouse_id", req.GetWarehouseId()); err != nil {
		return nil, mapErr(err)
	}
	if f.PurposeID, err = id[shared.PurposeID]("purpose_id", req.GetPurposeId()); err != nil {
		return nil, mapErr(err)
	}
	if f.SubtreeOf, err = id[shared.AccountID]("subtree_of", req.GetSubtreeOf()); err != nil {
		return nil, mapErr(err)
	}
	vs, err := a.qry.List(ctx, f)
	return call(vs, err, func(vs []app.AccountView) *ledgerv1.ListAccountsResponse {
		return &ledgerv1.ListAccountsResponse{Items: mapSlice(vs, viewMsg)}
	})
}

// FindByPurpose возвращает группу с назначением.
func (a *Account) FindByPurpose(ctx context.Context, req *ledgerv1.FindByPurposeRequest) (*ledgerv1.Account, error) {
	pid, err := id[shared.PurposeID]("purpose_id", req.GetPurposeId())
	if err != nil {
		return nil, mapErr(err)
	}
	v, err := a.qry.FindByPurpose(ctx, shared.PurposeKind(req.GetPurposeKind()), pid)
	return call(v, err, viewMsg)
}

// Tree возвращает поддерево с агрегированными остатками.
func (a *Account) Tree(ctx context.Context, req *ledgerv1.AccountTreeRequest) (*ledgerv1.AccountTreeResponse, error) {
	root, err := id[shared.AccountID]("root_id", req.GetRootId())
	if err != nil {
		return nil, mapErr(err)
	}
	if req.GetMaxDepth() < 0 {
		return nil, mapErr(shared.Validation("max_depth", "must not be negative").Reason("NOT_NEGATIVE"))
	}
	ns, err := a.qry.Tree(ctx, root, int(req.GetMaxDepth()))
	return call(ns, err, func(ns []queries.TreeNode) *ledgerv1.AccountTreeResponse {
		return &ledgerv1.AccountTreeResponse{Nodes: mapSlice(ns, func(n queries.TreeNode) *ledgerv1.AccountTreeNode {
			return &ledgerv1.AccountTreeNode{Account: accountMsg(n.Account), Qty: int64(n.Qty), QtyDefined: n.QtyDefined, Value: int64(n.Value)}
		})}
	})
}

// Close закрывает счёт.
func (a *Account) Close(ctx context.Context, req *ledgerv1.CloseAccountRequest) (*ledgerv1.Account, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	d, err := dateOf("date", req.GetDate())
	if err == nil && d == 0 {
		err = shared.Validation("date", "date is required").Reason("REQUIRED")
	}
	if err != nil {
		return nil, mapErr(err)
	}
	v, err := a.cmd.Close(ctx, aid, d)
	return call(v, err, viewMsg)
}

// Reopen снимает закрытие счёта.
func (a *Account) Reopen(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Account, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	v, err := a.cmd.Reopen(ctx, aid)
	return call(v, err, viewMsg)
}

// Delete удаляет лист.
func (a *Account) Delete(ctx context.Context, req *ledgerv1.IdRequest) (*ledgerv1.Empty, error) {
	aid, err := id[shared.AccountID]("id", req.GetId())
	if err != nil {
		return nil, mapErr(err)
	}
	if err = a.cmd.Delete(ctx, aid); err != nil {
		return nil, mapErr(err)
	}
	return &ledgerv1.Empty{}, nil
}

func systemMsg(b chart.SystemBinding) *ledgerv1.SystemAccount {
	return &ledgerv1.SystemAccount{Code: string(b.Code), Name: string(b.Name), Role: string(b.Role), Type: string(b.Type),
		IsGroup: b.IsGroup, AccountId: int64(b.AccountID)}
}

// ListSystem возвращает системные коды с привязкой.
func (a *Account) ListSystem(ctx context.Context, _ *ledgerv1.Empty) (*ledgerv1.ListSystemResponse, error) {
	bs, err := a.qry.ListSystem(ctx)
	return call(bs, err, func(bs []chart.SystemBinding) *ledgerv1.ListSystemResponse {
		return &ledgerv1.ListSystemResponse{Items: mapSlice(bs, systemMsg)}
	})
}

// SetSystem перепривязывает системный код.
func (a *Account) SetSystem(ctx context.Context, req *ledgerv1.SetSystemRequest) (*ledgerv1.SystemAccount, error) {
	aid, err := id[shared.AccountID]("account_id", req.GetAccountId())
	if err != nil {
		return nil, mapErr(err)
	}
	b, err := a.cmd.SetSystem(ctx, shared.SystemAccountCode(req.GetCode()), aid)
	return call(b, err, systemMsg)
}
