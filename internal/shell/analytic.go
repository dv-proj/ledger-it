package shell

import (
	"context"

	"github.com/dv-proj/ledger-it/internal/ledger"
)

// analyticDB - справочник аналитик, их значений и наборов в сервисе БД.
type analyticDB interface {
	ListAnalytics(ctx context.Context) ([]ledger.Analytic, error)
	CreateAnalytic(ctx context.Context, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error)
	UpdateAnalytic(ctx context.Context, id ledger.AnalyticID, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error)
	DeleteAnalytic(ctx context.Context, id ledger.AnalyticID) ([]ledger.Violation, error)
	MoveAnalytic(ctx context.Context, id ledger.AnalyticID, up bool) ([]ledger.Analytic, error)
	ListAnalyticValues(ctx context.Context, analytic ledger.AnalyticID) ([]ledger.AnalyticValue, error)
	CreateAnalyticValue(ctx context.Context, in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error)
	UpdateAnalyticValue(ctx context.Context, id ledger.AnalyticValueID,
		in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error)
	DeleteAnalyticValue(ctx context.Context, id ledger.AnalyticValueID) ([]ledger.Violation, error)
	ListAnalyticSets(ctx context.Context, f ledger.AnalyticSetFilter) ([]ledger.AnalyticSet, error)
	AddAnalyticSet(ctx context.Context, pairs []ledger.AnalyticPair) (ledger.AnalyticSet, bool, []ledger.Violation, error)
}

// ListAnalytics возвращает аналитики открытой БД в порядке приоритета.
func (s *Shell) ListAnalytics(ctx context.Context) ([]ledger.Analytic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListAnalytics(ctx)
}

// CreateAnalytic добавляет аналитику последней по приоритету; при нарушениях возвращает их.
func (s *Shell) CreateAnalytic(ctx context.Context, in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateAnalytic(ctx, in)
}

// UpdateAnalytic изменяет код и название аналитики; при нарушениях возвращает их.
func (s *Shell) UpdateAnalytic(ctx context.Context, id ledger.AnalyticID,
	in ledger.AnalyticInput) (ledger.Analytic, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateAnalytic(ctx, id, in)
}

// DeleteAnalytic удаляет аналитику вместе со значениями и наборами; если нельзя, возвращает нарушения.
func (s *Shell) DeleteAnalytic(ctx context.Context, id ledger.AnalyticID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteAnalytic(ctx, id)
}

// MoveAnalytic меняет аналитику местами с соседней выше или ниже и возвращает аналитики в новом порядке.
func (s *Shell) MoveAnalytic(ctx context.Context, id ledger.AnalyticID, up bool) ([]ledger.Analytic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.MoveAnalytic(ctx, id, up)
}

// ListAnalyticValues возвращает значения аналитики (0 - всех) в порядке обхода дерева.
func (s *Shell) ListAnalyticValues(ctx context.Context, analytic ledger.AnalyticID) ([]ledger.AnalyticValue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListAnalyticValues(ctx, analytic)
}

// CreateAnalyticValue добавляет значение аналитики; при нарушениях возвращает их.
func (s *Shell) CreateAnalyticValue(ctx context.Context,
	in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.CreateAnalyticValue(ctx, in)
}

// UpdateAnalyticValue изменяет значение аналитики (с переносом поддерева); при нарушениях возвращает их.
func (s *Shell) UpdateAnalyticValue(ctx context.Context, id ledger.AnalyticValueID,
	in ledger.AnalyticValueInput) (ledger.AnalyticValue, []ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.UpdateAnalyticValue(ctx, id, in)
}

// DeleteAnalyticValue удаляет значение без потомков вместе с его наборами; если нельзя, возвращает нарушения.
func (s *Shell) DeleteAnalyticValue(ctx context.Context, id ledger.AnalyticValueID) ([]ledger.Violation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.DeleteAnalyticValue(ctx, id)
}

// ListAnalyticSets возвращает наборы, удовлетворяющие фильтру.
func (s *Shell) ListAnalyticSets(ctx context.Context, f ledger.AnalyticSetFilter) ([]ledger.AnalyticSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.ListAnalyticSets(ctx, f)
}

// AddAnalyticSet находит или создает набор с составом pairs; created - набор создан.
func (s *Shell) AddAnalyticSet(ctx context.Context,
	pairs []ledger.AnalyticPair) (set ledger.AnalyticSet, created bool, vs []ledger.Violation, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.AddAnalyticSet(ctx, pairs)
}
