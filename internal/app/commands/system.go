package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/datatext"
	"github.com/dv-proj/ledger-it/internal/domain/catalog"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// System — служебные сценарии: инициализация, обслуживание.
type System struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewSystem создаёт сценарии System.
func NewSystem(uow app.UnitOfWork, clock shared.Clock) *System { return &System{uow, clock} }

// InitCmd — параметры System.Init.
type InitCmd struct {
	BaseCode           shared.Code
	BaseName           shared.Name
	BaseUnit           shared.Unit // "" = BaseCode
	BaseScale          shared.Scale
	Separator          shared.Separator // "" = по умолчанию
	CreateDefaultChart bool
	Language           shared.DataLanguage // язык начального наполнения; "" = RU_ru
	DateFormat         shared.SettingValue // шаблон даты; "" = DD.MM.YYYY
	TimeFormat         shared.SettingValue // шаблон времени; "" = HH:mm:ss
}

// Init выполняет однократную инициализацию: базовая валюта, настройки, план счетов по умолчанию.
func (s *System) Init(ctx context.Context, c InitCmd) (*settings.Settings, error) {
	var res *settings.Settings
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := r.Settings().Load(ctx)
		if err != nil {
			return err
		}
		if st.IsInitialized() {
			return shared.Conflict("the system is already initialized")
		}
		now := s.clock.Now()
		lang := shared.NormalizeLanguage(c.Language)
		txt := datatext.For(string(lang))
		// справочники и настройки заполняются здесь, а не миграциями; названия — на языке данных БД
		if err := r.Seeder().Seed(ctx, txt); err != nil {
			return err
		}
		if st, err = r.Settings().Load(ctx); err != nil {
			return err
		}
		if err := st.SetLanguage(lang); err != nil {
			return err
		}
		if c.Separator != "" {
			if _, err := st.Set(shared.SettingAccountSeparator, shared.SettingValue(c.Separator)); err != nil {
				return err
			}
		}
		for k, v := range map[shared.SettingKey]shared.SettingValue{
			shared.SettingDateFormat: c.DateFormat, shared.SettingTimeFormat: c.TimeFormat,
		} {
			if v == "" {
				continue
			}
			if _, err := st.Set(k, v); err != nil {
				return err
			}
		}
		unit := c.BaseUnit
		if unit == "" {
			unit = shared.Unit(c.BaseCode)
		}
		base, err := catalog.NewCommodity(catalog.NewCommodityParams{Code: c.BaseCode, Name: c.BaseName,
			Kind: shared.CommodityCurrency, Unit: unit, Scale: c.BaseScale, Note: shared.Note(txt.BaseNote), Now: now})
		if err != nil {
			return err
		}
		id, err := r.Commodities().Insert(ctx, base)
		if err != nil {
			return err
		}
		if err := st.Initialize(id, now); err != nil {
			return err
		}
		if err := r.Settings().Save(ctx, st, now); err != nil {
			return err
		}
		if c.CreateDefaultChart {
			if err := createDefaultChart(ctx, r, id, st.Separator(), now, txt); err != nil {
				return err
			}
		}
		res, err = r.Settings().Load(ctx)
		return err
	})
	return res, err
}

// RebuildTree пересчитывает lft/rgt/depth/full_code плана счетов; возвращает число изменённых счетов.
func (s *System) RebuildTree(ctx context.Context) (int, error) {
	var n int
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		var err error
		n, err = chart.NewAccountTree(r.Accounts()).Rebuild(ctx)
		return err
	})
	return n, err
}

// RecalculateBalances пересчитывает остатки счетов из проводок (пусто = все); возвращает исправленные расхождения.
func (s *System) RecalculateBalances(ctx context.Context, ids []shared.AccountID) ([]app.BalanceFix, error) {
	var res []app.BalanceFix
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		var err error
		res, err = r.Maintenance().RecalculateBalances(ctx, ids)
		return err
	})
	return res, err
}
