package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Settings — сценарии изменения настроек и шаблонов автосчетов.
type Settings struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewSettings создаёт сценарии Settings.
func NewSettings(uow app.UnitOfWork, clock shared.Clock) *Settings { return &Settings{uow, clock} }

// Set меняет настройку. Для разделителя дополнительно проверяются шаблоны кодов (коды счетов проверяет триггер БД).
func (s *Settings) Set(ctx context.Context, key shared.SettingKey, value shared.SettingValue) (settings.Entry, error) {
	var res settings.Entry
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		if res, err = st.Set(key, value); err != nil {
			return err
		}
		if key == shared.SettingAccountSeparator {
			ps, lerr := r.Purposes().List(ctx)
			if lerr != nil {
				return lerr
			}
			for _, p := range ps {
				if err = p.CheckSeparator(st.Separator()); err != nil {
					return err
				}
			}
		}
		return r.Settings().Save(ctx, st, s.clock.Now())
	})
	return res, err
}

// SetTemplatesCmd — изменение шаблонов вида назначения.
type SetTemplatesCmd struct {
	Kind  shared.PurposeKind
	Patch chart.TemplatesPatch
}

// SetAccountTemplates меняет шаблоны автосоздания; существующие счета не меняются.
func (s *Settings) SetAccountTemplates(ctx context.Context, c SetTemplatesCmd) (*chart.Purpose, error) {
	var res *chart.Purpose
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		p, err := r.Purposes().Get(ctx, c.Kind)
		if err != nil {
			return err
		}
		if err = p.SetTemplates(c.Patch, st.Separator()); err != nil {
			return err
		}
		if err = r.Purposes().Save(ctx, p, s.clock.Now()); err != nil {
			return err
		}
		res = p
		return nil
	})
	return res, err
}
