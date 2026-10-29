package jsonrpc

import (
	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// id проверяет идентификатор из запроса: неотрицательный (0 = «не задан»).
func id[T ~int64](field string, v int64) (T, error) {
	if v < 0 {
		return 0, shared.Validation(field, "must not be negative").Reason("NOT_NEGATIVE")
	}
	return T(v), nil
}

// opt применяет конвертер к необязательному полю: nil → nil.
func opt[S, D any](p *S, conv func(S) (D, error)) (*D, error) {
	if p == nil {
		return nil, nil //nolint:nilnil // отсутствие необязательного поля — не ошибка
	}
	d, err := conv(*p)
	return &d, err
}

func codeOf(s string) (shared.Code, error) { return shared.NewCode(s) }

func scaleOf(n int32) (shared.Scale, error) { return shared.NewScale(n) }

func dateOf(field string, v int32) (shared.Date, error) {
	if v == 0 {
		return 0, nil
	}
	d, err := shared.ParseDate(v)
	if e, ok := shared.AsError(err); ok {
		return 0, e.With("field", field)
	}
	return d, err
}

func idList(field string, vs []int64) ([]shared.AccountID, error) {
	res := make([]shared.AccountID, len(vs))
	for i, v := range vs {
		var err error
		if res[i], err = id[shared.AccountID](field, v); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func settingItem(e settings.Entry) *ledgerv1.SettingItem {
	v, _ := e.Effective()
	return &ledgerv1.SettingItem{Key: string(e.Key), ValueType: string(e.ValueType), Value: string(v),
		DefaultValue: string(e.Default), IsReadonly: e.ReadOnly}
}

func settingsList(es []settings.Entry) *ledgerv1.SettingsListResponse {
	res := &ledgerv1.SettingsListResponse{}
	for _, e := range es {
		res.Items = append(res.Items, settingItem(e))
	}
	return res
}

func accountMsg(v app.AccountView) *ledgerv1.Account {
	return &ledgerv1.Account{
		Id: int64(v.ID), ParentId: int64(v.ParentID), Lft: v.Set.Left, Rgt: v.Set.Right, Depth: v.Set.Depth,
		Code: string(v.Code), FullCode: string(v.FullCode), DisplayCode: string(v.DisplayCode), Name: string(v.Name),
		Type: string(v.Type), Role: string(v.Role), IsGroup: v.IsGroup, CommodityId: int64(v.CommodityID),
		CounterpartyId: int64(v.CounterpartyID), WarehouseId: int64(v.WarehouseID),
		PurposeKind: string(v.PurposeKind), PurposeId: int64(v.PurposeID), IsAuto: v.IsAuto,
		AutoCode: string(v.AutoCode), AutoName: string(v.AutoName), OpenedOn: int32(v.OpenedOn), ClosedOn: int32(v.ClosedOn),
		BalanceQty: int64(v.BalanceQty), BalanceValue: int64(v.BalanceValue), Note: string(v.Note),
		CreatedAt: int64(v.CreatedAt), UpdatedAt: int64(v.UpdatedAt),
	}
}

func regeneratedMsgs(rs []chart.Regenerated) []*ledgerv1.RegeneratedAccount {
	res := make([]*ledgerv1.RegeneratedAccount, len(rs))
	for i, r := range rs {
		res[i] = &ledgerv1.RegeneratedAccount{AccountId: int64(r.AccountID), OldFullCode: string(r.OldFullCode),
			NewFullCode: string(r.NewFullCode)}
	}
	return res
}

func commodityMsg(s catalog.CommoditySnapshot) *ledgerv1.Commodity {
	return &ledgerv1.Commodity{Id: int64(s.ID), Code: string(s.Code), Name: string(s.Name), Kind: string(s.Kind), Unit: string(s.Unit),
		Scale: int32(s.Scale), DefaultExpenseAccountId: int64(s.DefaultExpenseAccountID), IsActive: s.Active, Note: string(s.Note),
		CreatedAt: int64(s.CreatedAt), UpdatedAt: int64(s.UpdatedAt)}
}

func warehouseMsg(s catalog.WarehouseSnapshot) *ledgerv1.Warehouse {
	return &ledgerv1.Warehouse{Id: int64(s.ID), Code: string(s.Code), Name: string(s.Name), IsActive: s.Active, Note: string(s.Note),
		CreatedAt: int64(s.CreatedAt), UpdatedAt: int64(s.UpdatedAt)}
}

func counterpartyMsg(s catalog.CounterpartySnapshot) *ledgerv1.Counterparty {
	return &ledgerv1.Counterparty{Id: int64(s.ID), Code: string(s.Code), Name: string(s.Name), KindId: int64(s.KindID), IsActive: s.Active,
		Note: string(s.Note), CreatedAt: int64(s.CreatedAt), UpdatedAt: int64(s.UpdatedAt)}
}

func mapSlice[S, D any](in []S, f func(S) D) []D {
	out := make([]D, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
