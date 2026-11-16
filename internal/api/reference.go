package api

import (
	"context"
	"fmt"
	"math"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/i18n"
	"github.com/dv-proj/ledger-it/internal/ledger"
)

// ReferenceService реализует ledgerpb.ReferenceServiceServer: встроенные справочники.
type ReferenceService struct{}

var _ ledgerpb.ReferenceServiceServer = (*ReferenceService)(nil)

// NewReferenceService создает сервис справочников.
func NewReferenceService() *ReferenceService {
	return &ReferenceService{}
}

// ListCurrencies возвращает валюты ISO 4217 с названиями на заданном языке, отсортированные по коду.
func (*ReferenceService) ListCurrencies(_ context.Context, req *ledgerpb.ListCurrenciesRequest) (*ledgerpb.ListCurrenciesResponse, error) {
	lang := i18n.Lang(req.GetLanguage())
	if !i18n.Exists(lang) {
		return nil, invalidParams(fmt.Sprintf("unknown language %q", req.GetLanguage()))
	}
	list := ledger.ISOCurrencies(lang)
	res := &ledgerpb.ListCurrenciesResponse{Currencies: make([]*ledgerpb.Currency, len(list))}
	for i, c := range list {
		res.Currencies[i] = &ledgerpb.Currency{Id: string(c.ID), Symbol: c.Symbol, Name: c.Name, Denom: denomToProto(c.Denom)}
	}
	return res, nil
}

// denomToProto переводит Denom в int32 протокола; допустимые Denom (до 1000000) всегда помещаются.
func denomToProto(d ledger.Denom) int32 {
	if d < 0 || d > math.MaxInt32 {
		return 0
	}
	return int32(d)
}
