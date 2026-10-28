package chart

import (
	"context"
	"fmt"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
	"github.com/dv-proj/ledger-it/internal/domain/shared/tree"
)

// AccountTree — доменный сервис дерева счетов: вставка, удаление, перемещение, смена кода (nested sets + full_code).
// Все методы предполагают, что вызваны внутри одной транзакции БД.
type AccountTree struct {
	repo Repository
}

// NewAccountTree создаёт сервис.
func NewAccountTree(repo Repository) *AccountTree { return &AccountTree{repo: repo} }

// parentOf загружает и проверяет будущего родителя (nil для корня).
func (t *AccountTree) parentOf(ctx context.Context, id shared.AccountID, typ shared.AccountType) (*Account, error) {
	if id == 0 {
		return nil, nil //nolint:nilnil // nil без ошибки — корень, родителя нет
	}
	p, err := t.repo.Get(ctx, id)
	if err != nil {
		if shared.IsNotFound(err) {
			return nil, shared.Validation("parent_id", "parent account not found").Reason("PARENT_NOT_FOUND")
		}
		return nil, err
	}
	switch {
	case !p.isGroup:
		return nil, shared.TreeConflict("parent %s is not a group", p.fullCode).Reason("PARENT_NOT_GROUP")
	case p.typ != typ:
		return nil, shared.TreeConflict("parent type %s differs from %s", p.typ, typ).Reason("PARENT_TYPE_MISMATCH").With("parent_type", string(p.typ)).With("type", string(typ))
	}
	return p, nil
}

func hasCode(nodes []tree.Node[shared.AccountID], code shared.Code, except shared.AccountID) bool {
	for _, n := range nodes {
		if n.Code == code && n.ID != except {
			return true
		}
	}
	return false
}

func childFullCode(p *Account, c shared.Code) shared.FullCode {
	if p == nil {
		return shared.FullCode(c)
	}
	return p.fullCode.Append(c)
}

func dupCode(c shared.Code) error {
	return shared.InvalidCode("code %q already exists in the parent group", string(c)).With("code", string(c)).Reason("CODE_DUPLICATE_IN_PARENT")
}

// Insert вставляет новый счёт на место по порядку кодов; заполняет id, положение и full_code.
func (t *AccountTree) Insert(ctx context.Context, a *Account) error {
	parent, err := t.parentOf(ctx, a.parentID, a.typ)
	if err != nil {
		return err
	}
	sibs, err := t.repo.Siblings(ctx, a.parentID)
	if err != nil {
		return err
	}
	if hasCode(sibs, a.code, 0) {
		return dupCode(a.code)
	}
	var ps *shared.NestedSet
	if parent != nil {
		ps = &parent.set
	}
	pos, depth := tree.Position(ps, sibs, a.code, 0)
	if err = t.repo.Shift(ctx, tree.InsertShift(pos)); err != nil {
		return err
	}
	a.place(a.parentID, shared.NestedSet{Left: pos, Right: pos + 1, Depth: depth}, childFullCode(parent, a.code))
	id, err := t.repo.Insert(ctx, a)
	if err != nil {
		return err
	}
	a.id = id
	return nil
}

// Delete удаляет лист и закрывает место в нумерации. Узел с потомками → TREE_CONFLICT.
func (t *AccountTree) Delete(ctx context.Context, a *Account) error {
	if !a.set.IsLeaf() {
		return shared.TreeConflict("account %s has %d descendants", a.fullCode, a.set.Descendants()).Reason("HAS_DESCENDANTS").With("count", int(a.set.Descendants()))
	}
	if err := t.repo.Delete(ctx, a.id); err != nil {
		return err
	}
	return t.repo.Shift(ctx, tree.DeleteShift(a.set))
}

// Move переносит поддерево под нового родителя (0 = в корень), сохраняя код.
func (t *AccountTree) Move(ctx context.Context, a *Account, newParent shared.AccountID) error {
	return t.relocate(ctx, a, newParent, a.code)
}

// ChangeCode меняет код счёта: пересчитывает full_code поддерева и переставляет узел среди братьев.
func (t *AccountTree) ChangeCode(ctx context.Context, a *Account, code shared.Code) error {
	return t.relocate(ctx, a, a.parentID, code)
}

func (t *AccountTree) relocate(ctx context.Context, a *Account, newParent shared.AccountID, code shared.Code) error {
	if newParent == a.parentID && code == a.code {
		return nil
	}
	if newParent == a.id {
		return shared.TreeConflict("cannot move an account into itself").Reason("MOVE_INTO_SELF")
	}
	parent, err := t.parentOf(ctx, newParent, a.typ)
	if err != nil {
		return err
	}
	if parent != nil && a.set.Contains(parent.set) {
		return shared.TreeConflict("cannot move %s into its own subtree", a.fullCode).Reason("MOVE_INTO_OWN_SUBTREE")
	}
	sibs, err := t.repo.Siblings(ctx, newParent)
	if err != nil {
		return err
	}
	if hasCode(sibs, code, a.id) {
		return dupCode(code)
	}
	var ps *shared.NestedSet
	if parent != nil {
		ps = &parent.set
	}
	pos, depth := tree.Position(ps, sibs, code, a.id)
	plan := tree.PlanMove(a.set, pos, depth)
	newFull := childFullCode(parent, code)
	steps := []func() error{
		func() error { return t.repo.Detach(ctx, a.set) },
		func() error { return t.repo.Shift(ctx, plan.Close) },
		func() error { return t.repo.Shift(ctx, plan.Open) },
		func() error {
			return t.repo.Attach(ctx, AttachSpec{Root: a.id, Parent: newParent, Code: code, Offset: plan.Offset, DepthDelta: plan.DepthDelta})
		},
		func() error {
			moved := shared.NestedSet{Left: plan.NewLeft, Right: plan.NewLeft + a.set.Right - a.set.Left}
			return t.repo.RewriteFullCodes(ctx, moved, a.fullCode, newFull)
		},
	}
	for _, step := range steps {
		if err = step(); err != nil {
			return err
		}
	}
	return nil
}

// Issue — нарушение целостности дерева.
type Issue struct {
	AccountID shared.AccountID
	Message   string
}

// Check проверяет инварианты nested sets и full_code всех счетов.
func (t *AccountTree) Check(ctx context.Context) ([]Issue, error) {
	rows, err := t.repo.Rows(ctx)
	if err != nil {
		return nil, err
	}
	nodes := make([]tree.Node[shared.AccountID], len(rows))
	byID := make(map[shared.AccountID]Row, len(rows))
	for i, r := range rows {
		nodes[i] = r.Node
		byID[r.ID] = r
	}
	var issues []Issue
	for _, v := range tree.Check(nodes) {
		issues = append(issues, Issue{v.ID, "nested sets: " + v.Msg})
	}
	for _, r := range rows {
		want := childFullCode(nil, r.Code)
		if p, ok := byID[r.Parent]; ok {
			want = p.FullCode.Append(r.Code)
		}
		if r.FullCode != want {
			issues = append(issues, Issue{r.ID, fmt.Sprintf("full_code %q, want %q", r.FullCode, want)})
		}
	}
	return issues, nil
}

// Rebuild пересчитывает lft/rgt/depth/full_code по parent_id и порядку кодов; возвращает число изменённых счетов.
func (t *AccountTree) Rebuild(ctx context.Context) (int, error) {
	rows, err := t.repo.Rows(ctx)
	if err != nil {
		return 0, err
	}
	nodes := make([]tree.Node[shared.AccountID], len(rows))
	for i, r := range rows {
		nodes[i] = r.Node
	}
	built, err := tree.Rebuild(nodes)
	if err != nil {
		return 0, err
	}
	full := make(map[shared.AccountID]shared.FullCode, len(rows)) // полный код по цепочке родителей (мемоизация)
	byID := make(map[shared.AccountID]tree.Node[shared.AccountID], len(built))
	for _, n := range built {
		byID[n.ID] = n
	}
	var calc func(id shared.AccountID) shared.FullCode
	calc = func(id shared.AccountID) shared.FullCode {
		if f := full[id]; f != "" {
			return f
		}
		n := byID[id]
		f := childFullCode(nil, n.Code)
		if n.Parent != 0 {
			f = calc(n.Parent).Append(n.Code)
		}
		full[id] = f
		return f
	}
	var changed []Row
	for i, n := range built {
		if f := calc(n.ID); n.Set != rows[i].Set || f != rows[i].FullCode {
			changed = append(changed, Row{Node: n, FullCode: f})
		}
	}
	if len(changed) == 0 {
		return 0, nil
	}
	return len(changed), t.repo.ApplyLayout(ctx, changed)
}
