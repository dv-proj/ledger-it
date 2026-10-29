package chart

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// SystemAccounts — доменный сервис привязки системных кодов к счетам.
type SystemAccounts struct {
	accounts Repository
	repo     SystemAccountRepository
}

// NewSystemAccounts создаёт сервис.
func NewSystemAccounts(accounts Repository, repo SystemAccountRepository) *SystemAccounts {
	return &SystemAccounts{accounts: accounts, repo: repo}
}

// Resolve возвращает id привязанного счёта; не привязан → NOT_FOUND.
func (s *SystemAccounts) Resolve(ctx context.Context, code shared.SystemAccountCode) (shared.AccountID, error) {
	b, err := s.repo.Get(ctx, code)
	if err != nil {
		return 0, err
	}
	if b.AccountID == 0 {
		return 0, shared.NotFound("system account", code).With("system_code", string(code))
	}
	return b.AccountID, nil
}

// Bind привязывает (или перепривязывает) системный код к счёту после проверки роли, типа и признака группы.
func (s *SystemAccounts) Bind(ctx context.Context, code shared.SystemAccountCode, id shared.AccountID) (SystemBinding, error) {
	b, err := s.repo.Get(ctx, code)
	if err != nil {
		return SystemBinding{}, err
	}
	a, err := s.accounts.Get(ctx, id)
	if err != nil {
		if shared.IsNotFound(err) {
			return SystemBinding{}, shared.Validation("account_id", "account not found").Reason("ACCOUNT_NOT_FOUND")
		}
		return SystemBinding{}, err
	}
	if err = a.MatchesSystem(b); err != nil {
		return SystemBinding{}, err
	}
	if err = s.repo.Bind(ctx, code, id); err != nil {
		return SystemBinding{}, err
	}
	b.AccountID = id
	return b, nil
}
