package server_test

import (
	"fmt"
	"math/rand"
	"testing"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// node — модель счёта на стороне теста.
type node struct {
	id, parent int64
	code, typ  string
	group      bool
	mine       bool // создан тестом (можно удалять)
}

// Случайная последовательность из 200 вставок, перемещений, переименований и удалений (seed фиксирован)
// сохраняет инварианты nested sets, а результат совпадает с System.RebuildTree.
func TestRandomTreeOperations(t *testing.T) {
	e := newDemoEnv(t) // начальное дерево — план счетов тестовой БД с автосчетами и группами назначения
	rng := rand.New(rand.NewSource(20261027))
	model := map[int64]*node{}
	for _, a := range e.listAll() {
		model[a.Id] = &node{id: a.Id, parent: a.ParentId, code: a.Code, typ: a.Type, group: a.IsGroup}
	}
	types := []string{"asset", "liability", "income", "expense", "equity"}
	leafRole := map[string]string{"asset": "cash", "liability": "other_liability", "income": "income", "expense": "expense", "equity": "equity"}
	ids := func(filter func(*node) bool) []int64 {
		var res []int64
		for id, n := range model {
			if filter(n) {
				res = append(res, id)
			}
		}
		// детерминированный порядок для воспроизводимости
		for i := range res {
			for j := i + 1; j < len(res); j++ {
				if res[j] < res[i] {
					res[i], res[j] = res[j], res[i]
				}
			}
		}
		return res
	}
	pick := func(l []int64) int64 {
		if len(l) == 0 {
			return -1
		}
		return l[rng.Intn(len(l))]
	}
	taken := func(parent int64, code string, except int64) bool {
		for _, n := range model {
			if n.parent == parent && n.code == code && n.id != except {
				return true
			}
		}
		return false
	}
	inSubtree := func(id, of int64) bool { // id лежит в поддереве of
		for cur := id; cur != 0; cur = model[cur].parent {
			if cur == of {
				return true
			}
		}
		return false
	}
	newCode := func() string { return fmt.Sprintf("N%02d", rng.Intn(24)) }
	pickParent := func(typ string, exclude int64) int64 {
		if rng.Intn(8) == 0 {
			return 0
		}
		cands := ids(func(n *node) bool { return n.group && n.typ == typ && (exclude == 0 || !inSubtree(n.id, exclude)) })
		if p := pick(cands); p > 0 {
			return p
		}
		return 0
	}

	done, counts := 0, map[string]int{}
	for attempts := 0; done < 200 && attempts < 5000; attempts++ {
		switch r := rng.Intn(20); {
		case r < 9: // вставка
			typ := types[rng.Intn(len(types))]
			parent := pickParent(typ, 0)
			code := newCode()
			if taken(parent, code, 0) {
				continue
			}
			group := rng.Intn(2) == 0
			req := &ledgerv1.CreateAccountRequest{ParentId: parent, Code: code, Name: code, Type: typ, Role: "group", IsGroup: group}
			if !group {
				req.Role, req.CommodityId = leafRole[typ], 1
			}
			a := must(e.acc.Create(e.ctx, req))
			model[a.Id] = &node{id: a.Id, parent: parent, code: code, typ: typ, group: group, mine: true}
			counts["create"]++
		case r < 13: // перемещение
			id := pick(ids(func(*node) bool { return true }))
			n := model[id]
			parent := pickParent(n.typ, id)
			if parent == n.parent || taken(parent, n.code, id) {
				continue
			}
			must(e.acc.Move(e.ctx, &ledgerv1.MoveAccountRequest{Id: id, NewParentId: parent}))
			n.parent = parent
			counts["move"]++
		case r < 17: // переименование
			id := pick(ids(func(*node) bool { return true }))
			n := model[id]
			code := newCode()
			if code == n.code || taken(n.parent, code, id) {
				continue
			}
			must(e.acc.Update(e.ctx, &ledgerv1.UpdateAccountRequest{Id: id, Code: &code}))
			n.code = code
			counts["rename"]++
		default: // удаление листа, созданного тестом
			id := pick(ids(func(n *node) bool {
				if !n.mine {
					return false
				}
				for _, c := range model {
					if c.parent == n.id {
						return false
					}
				}
				return true
			}))
			if id < 0 {
				continue
			}
			must(e.acc.Delete(e.ctx, &ledgerv1.IdRequest{Id: id}))
			delete(model, id)
			counts["delete"]++
		}
		done++
		if done%20 == 0 {
			if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
				t.Fatalf("after %d ops: %v", done, v.Issues)
			}
		}
	}
	if done != 200 || counts["create"] < 20 || counts["move"] < 10 || counts["rename"] < 10 || counts["delete"] < 5 {
		t.Fatalf("test degenerated: done=%d %v", done, counts)
	}

	before := e.listAll()
	if len(before) != len(model) {
		t.Fatalf("accounts: %d, model: %d", len(before), len(model))
	}
	full := map[int64]string{}
	for _, a := range before {
		full[a.Id] = a.FullCode
	}
	for _, a := range before {
		n := model[a.Id]
		want := a.Code
		if n.parent != 0 {
			want = full[n.parent] + "|" + n.code
		}
		if a.ParentId != n.parent || a.Code != n.code || a.FullCode != want {
			t.Fatalf("account %d: %+v, model %+v, want full_code %q", a.Id, a, n, want)
		}
	}
	if v := must(e.sys.CheckIntegrity(e.ctx, &ledgerv1.Empty{})); len(v.Issues) != 0 {
		t.Fatalf("final integrity: %v", v.Issues)
	}
	// RebuildTree ничего не меняет: состояние совпадает с пересчётом по parent_id и порядку кодов
	if r := must(e.sys.RebuildTree(e.ctx, &ledgerv1.Empty{})); r.Changed != 0 {
		t.Fatalf("RebuildTree changed %d accounts", r.Changed)
	}
	after := e.listAll()
	for i := range before {
		b, a := before[i], after[i]
		if b.Id != a.Id || b.Lft != a.Lft || b.Rgt != a.Rgt || b.Depth != a.Depth || b.FullCode != a.FullCode {
			t.Fatalf("row %d differs after rebuild: %+v vs %+v", i, b, a)
		}
	}
	// нумерация 1..2N
	if last := after[len(after)-1]; len(after) > 0 && last.Rgt <= 0 {
		t.Fatal("bad numbering")
	}
	seen := map[int64]bool{}
	for _, a := range after {
		for _, v := range []int64{a.Lft, a.Rgt} {
			if v < 1 || v > int64(2*len(after)) || seen[v] {
				t.Fatalf("bad bound %d (n=%d)", v, len(after))
			}
			seen[v] = true
		}
	}
}
