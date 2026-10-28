package commands

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/app"
	"github.com/dv-proj/ledger-it/internal/domain/chart"
	"github.com/dv-proj/ledger-it/internal/domain/settings"
	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Accounts — сценарии плана счетов.
type Accounts struct {
	uow   app.UnitOfWork
	clock shared.Clock
}

// NewAccounts создаёт сценарии плана счетов.
func NewAccounts(uow app.UnitOfWork, clock shared.Clock) *Accounts { return &Accounts{uow, clock} }

// baseOnly: счета доходов, расходов и капитала ведутся только в базовой валюте.
func baseOnly(st *settings.Settings, a *chart.Account) error {
	base, _ := st.BaseCommodity()
	switch a.Type() {
	case shared.TypeIncome, shared.TypeExpense, shared.TypeEquity:
		if !a.IsGroup() && a.CommodityID() != base {
			return shared.Validation("commodity_id", "income, expense and equity accounts must be in the base currency")
		}
	}
	return nil
}

// Create создаёт счёт и вставляет его в дерево.
func (s *Accounts) Create(ctx context.Context, p chart.NewAccountParams) (app.AccountView, error) {
	var res app.AccountView
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		p.Separator, p.Now, p.IsAuto, p.AutoCode, p.AutoName = st.Separator(), s.clock.Now(), false, "", ""
		a, err := chart.NewAccount(p)
		if err != nil {
			return err
		}
		if err = baseOnly(st, a); err != nil {
			return err
		}
		if err = chart.ValidatePurpose(ctx, app.Deps(r), a); err != nil {
			return err
		}
		if err = chart.NewAccountTree(r.Accounts()).Insert(ctx, a); err != nil {
			return err
		}
		stored, err := r.Accounts().Get(ctx, a.ID())
		res = app.ViewOf(stored, st.Separator())
		return err
	})
	return res, err
}

// PurposeChange — установка (или снятие при пустых значениях) назначения.
type PurposeChange struct {
	Kind shared.PurposeKind
	ID   shared.PurposeID
}

// UpdateAccount — изменение счёта; nil = не менять.
type UpdateAccount struct {
	ID          shared.AccountID
	Code        *shared.Code
	Name        *shared.Name
	Note        *shared.Note
	Purpose     *PurposeChange
	Type        *shared.AccountType
	Role        *shared.AccountRole
	CommodityID *shared.CommodityID
}

// Update меняет счёт. Тип, роль и commodity — только если нет проводок.
func (s *Accounts) Update(ctx context.Context, u UpdateAccount) (app.AccountView, error) {
	var res app.AccountView
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		a, err := r.Accounts().Get(ctx, u.ID)
		if err != nil {
			return err
		}
		if err = s.applyUpdate(ctx, r, st, a, u); err != nil {
			return err
		}
		if err = changeCode(ctx, r, st, a, u.Code); err != nil {
			return err
		}
		return s.load(ctx, r, st, u.ID, &res)
	})
	return res, err
}

// applyUpdate применяет к счёту изменения u, кроме кода, и сохраняет его.
func (s *Accounts) applyUpdate(ctx context.Context, r app.Repositories, st *settings.Settings, a *chart.Account,
	u UpdateAccount) error {
	now := s.clock.Now()
	if u.Name != nil {
		if err := a.Rename(*u.Name, now); err != nil {
			return err
		}
	}
	if u.Note != nil {
		a.SetNote(*u.Note, now)
	}
	if u.Type != nil || u.Role != nil || u.CommodityID != nil {
		if err := s.reclassify(ctx, r, st, a, u, now); err != nil {
			return err
		}
	}
	if u.Purpose != nil {
		if err := a.SetPurpose(u.Purpose.Kind, u.Purpose.ID, now); err != nil {
			return err
		}
		if err := chart.ValidatePurpose(ctx, app.Deps(r), a); err != nil {
			return err
		}
	}
	return r.Accounts().Save(ctx, a)
}

// changeCode меняет код счёта, если он задан и отличается от текущего.
func changeCode(ctx context.Context, r app.Repositories, st *settings.Settings, a *chart.Account, code *shared.Code) error {
	if code == nil || *code == a.Code() {
		return nil
	}
	if err := code.ValidateFor(st.Separator()); err != nil {
		return err
	}
	return chart.NewAccountTree(r.Accounts()).ChangeCode(ctx, a, *code)
}

func (s *Accounts) reclassify(ctx context.Context, r app.Repositories, st *settings.Settings, a *chart.Account, u UpdateAccount,
	now shared.DateTime) error {
	has, err := r.Accounts().HasPostings(ctx, a.ID())
	if err != nil {
		return err
	}
	if has {
		return shared.Conflict("type, role and commodity cannot be changed: the account has postings")
	}
	typ, role, cm := a.Type(), a.Role(), a.CommodityID()
	if u.Type != nil {
		typ = *u.Type
	}
	if u.Role != nil {
		role = *u.Role
	}
	if u.CommodityID != nil {
		cm = *u.CommodityID
	}
	if err = checkTypeChange(ctx, r, a, typ); err != nil {
		return err
	}
	if err = a.Reclassify(typ, role, cm, now); err != nil {
		return err
	}
	return baseOnly(st, a)
}

// checkTypeChange: тип должен совпадать с типом родителя; у группы не должно быть потомков.
func checkTypeChange(ctx context.Context, r app.Repositories, a *chart.Account, typ shared.AccountType) error {
	if typ == a.Type() {
		return nil
	}
	if a.ParentID() != 0 {
		p, err := r.Accounts().Get(ctx, a.ParentID())
		if err != nil {
			return err
		}
		if p.Type() != typ {
			return shared.TreeConflict("type %s differs from the parent type %s", typ, p.Type())
		}
	}
	if !a.Set().IsLeaf() {
		return shared.TreeConflict("the type of an account with descendants cannot be changed")
	}
	return nil
}

func (s *Accounts) load(ctx context.Context, r app.Repositories, st *settings.Settings, id shared.AccountID, out *app.AccountView) error {
	a, err := r.Accounts().Get(ctx, id)
	if err != nil {
		return err
	}
	*out = app.ViewOf(a, st.Separator())
	return nil
}

// Move переносит поддерево под нового родителя (0 = в корень).
func (s *Accounts) Move(ctx context.Context, id, newParent shared.AccountID) (app.AccountView, error) {
	var res app.AccountView
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		a, err := r.Accounts().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = chart.NewAccountTree(r.Accounts()).Move(ctx, a, newParent); err != nil {
			return err
		}
		return s.load(ctx, r, st, id, &res)
	})
	return res, err
}

// Close закрывает счёт на дату; остаток должен быть нулевым.
func (s *Accounts) Close(ctx context.Context, id shared.AccountID, on shared.Date) (app.AccountView, error) {
	return s.changeState(ctx, id, func(a *chart.Account, now shared.DateTime) error { return a.Close(on, now) })
}

// Reopen снимает закрытие счёта.
func (s *Accounts) Reopen(ctx context.Context, id shared.AccountID) (app.AccountView, error) {
	return s.changeState(ctx, id, func(a *chart.Account, now shared.DateTime) error { a.Reopen(now); return nil })
}

func (s *Accounts) changeState(ctx context.Context, id shared.AccountID, f func(*chart.Account,
	shared.DateTime) error) (app.AccountView, error) {
	var res app.AccountView
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		st, err := app.RequireInit(ctx, r)
		if err != nil {
			return err
		}
		a, err := r.Accounts().Get(ctx, id)
		if err != nil {
			return err
		}
		if err = f(a, s.clock.Now()); err != nil {
			return err
		}
		if err = r.Accounts().Save(ctx, a); err != nil {
			return err
		}
		return s.load(ctx, r, st, id, &res)
	})
	return res, err
}

// Delete удаляет лист без проводок и ссылок.
func (s *Accounts) Delete(ctx context.Context, id shared.AccountID) error {
	return s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		a, err := r.Accounts().Get(ctx, id)
		if err != nil {
			return err
		}
		if !a.Set().IsLeaf() {
			return shared.TreeConflict("account %s has descendants", a.FullCode())
		}
		has, err := r.Accounts().HasPostings(ctx, id)
		if err != nil {
			return err
		}
		if has {
			return shared.Conflict("account %s has postings", a.FullCode())
		}
		ref, err := r.Accounts().IsReferenced(ctx, id)
		if err != nil {
			return err
		}
		if ref {
			return shared.Conflict("account %s is referenced by other objects", a.FullCode())
		}
		return chart.NewAccountTree(r.Accounts()).Delete(ctx, a)
	})
}

// SetSystem перепривязывает системный код к счёту.
func (s *Accounts) SetSystem(ctx context.Context, code shared.SystemAccountCode, id shared.AccountID) (chart.SystemBinding, error) {
	var res chart.SystemBinding
	err := s.uow.Do(ctx, func(ctx context.Context, r app.Repositories) error {
		if _, err := app.RequireInit(ctx, r); err != nil {
			return err
		}
		var err error
		res, err = chart.NewSystemAccounts(r.Accounts(), r.SystemAccounts()).Bind(ctx, code, id)
		return err
	})
	return res, err
}
