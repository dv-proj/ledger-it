package tree

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

type nd = Node[int]

// forest — модель таблицы в памяти; повторяет те же шаги, что SQL-репозиторий.
type forest struct {
	nodes []nd
	next  int
}

func (f *forest) idx(id int) int {
	return slices.IndexFunc(f.nodes, func(n nd) bool { return n.ID == id })
}

func (f *forest) shift(s Shift) {
	for i := range f.nodes {
		if f.nodes[i].Set.Left >= s.From {
			f.nodes[i].Set.Left += s.Delta
		}
		if f.nodes[i].Set.Right >= s.From {
			f.nodes[i].Set.Right += s.Delta
		}
	}
}

func (f *forest) siblings(parent int) []nd {
	var res []nd
	for _, n := range f.nodes {
		if n.Parent == parent {
			res = append(res, n)
		}
	}
	slices.SortFunc(res, func(a, b nd) int { return int(a.Set.Left - b.Set.Left) })
	return res
}

func (f *forest) pos(parent int, code shared.Code, exclude int) (int64, int32) {
	var ps *shared.NestedSet
	if parent != 0 {
		ps = &f.nodes[f.idx(parent)].Set
	}
	return Position(ps, f.siblings(parent), code, exclude)
}

func (f *forest) insert(parent int, code shared.Code) int {
	pos, depth := f.pos(parent, code, 0)
	f.shift(InsertShift(pos))
	f.next++
	f.nodes = append(f.nodes, nd{ID: f.next, Parent: parent, Code: code, Set: shared.NestedSet{Left: pos, Right: pos + 1, Depth: depth}})
	return f.next
}

func (f *forest) delete(id int) {
	i := f.idx(id)
	s := f.nodes[i].Set
	f.nodes = slices.Delete(f.nodes, i, i+1)
	f.shift(DeleteShift(s))
}

// relocate — перемещение и/или смена кода.
func (f *forest) relocate(id, parent int, code shared.Code) {
	i := f.idx(id)
	sub := f.nodes[i].Set
	pos, depth := f.pos(parent, code, id)
	plan := PlanMove(sub, pos, depth)
	for j := range f.nodes { // Detach
		if s := f.nodes[j].Set; s.Left >= sub.Left && s.Right <= sub.Right {
			f.nodes[j].Set.Left, f.nodes[j].Set.Right = -s.Right, -s.Left
		}
	}
	f.shift(plan.Close)
	f.shift(plan.Open)
	for j := range f.nodes { // Attach
		if s := f.nodes[j].Set; s.Left < 0 {
			f.nodes[j].Set.Left, f.nodes[j].Set.Right = plan.Offset-s.Right, plan.Offset-s.Left
			f.nodes[j].Set.Depth += plan.DepthDelta
		}
	}
	f.nodes[i].Parent, f.nodes[i].Code = parent, code
}

func (f *forest) inSubtree(id, of int) bool {
	return f.nodes[of].Set.Contains(f.nodes[f.idx(id)].Set)
}

func mustValid(t *testing.T, f *forest, step string) {
	t.Helper()
	if v := Check(f.nodes); len(v) > 0 {
		t.Fatalf("%s: %v", step, v)
	}
	re, err := Rebuild(f.nodes)
	if err != nil {
		t.Fatal(err)
	}
	for i := range re {
		if re[i].Set != f.nodes[i].Set {
			t.Fatalf("%s: node %d: rebuild %v != actual %v", step, re[i].ID, re[i].Set, f.nodes[i].Set)
		}
	}
}

func TestInsertDeleteMove(t *testing.T) {
	f := &forest{}
	b := f.insert(0, "B")
	a := f.insert(0, "A") // встаёт перед B
	if f.nodes[f.idx(a)].Set.Left != 1 || f.nodes[f.idx(b)].Set.Left != 3 {
		t.Fatalf("roots: %+v", f.nodes)
	}
	c := f.insert(b, "C")
	d := f.insert(b, "A") // перед C
	mustValid(t, f, "insert")
	if f.nodes[f.idx(d)].Set.Left > f.nodes[f.idx(c)].Set.Left {
		t.Fatal("sibling order")
	}
	f.relocate(b, a, "B") // B с потомками под A
	mustValid(t, f, "move under A")
	if f.nodes[f.idx(b)].Set.Depth != 1 || f.nodes[f.idx(c)].Set.Depth != 2 {
		t.Fatalf("depth %+v", f.nodes)
	}
	f.relocate(b, 0, "Z") // в корень под новым кодом
	mustValid(t, f, "move to root")
	f.delete(c)
	f.delete(d)
	mustValid(t, f, "delete")
	if len(f.nodes) != 2 {
		t.Fatal("size")
	}
}

func TestRandomOps(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	f := &forest{}
	code := func() shared.Code { return shared.Code(fmt.Sprintf("C%02d", rng.Intn(40))) }
	free := func(parent int, c shared.Code, self int) bool {
		for _, s := range f.siblings(parent) {
			if s.Code == c && s.ID != self {
				return false
			}
		}
		return true
	}
	for step := 0; step < 2000; step++ {
		pick := func() int { return f.nodes[rng.Intn(len(f.nodes))].ID }
		parent := 0
		if len(f.nodes) > 0 && rng.Intn(4) > 0 {
			parent = pick()
		}
		switch op := rng.Intn(10); {
		case op < 5 || len(f.nodes) < 3:
			if c := code(); free(parent, c, 0) {
				f.insert(parent, c)
			}
		case op < 7: // перемещение
			id := pick()
			if parent != 0 && f.inSubtree(parent, f.idx(id)) {
				continue
			}
			if c := f.nodes[f.idx(id)].Code; free(parent, c, id) {
				f.relocate(id, parent, c)
			}
		case op < 9: // смена кода
			id := pick()
			if c := code(); free(f.nodes[f.idx(id)].Parent, c, id) {
				f.relocate(id, f.nodes[f.idx(id)].Parent, c)
			}
		default: // удаление листа
			if id := pick(); f.nodes[f.idx(id)].Set.IsLeaf() {
				f.delete(id)
			}
		}
		mustValid(t, f, fmt.Sprintf("step %d", step))
	}
	if len(f.nodes) < 10 {
		t.Fatalf("test degenerated: %d nodes", len(f.nodes))
	}
}

func TestCheckFindsViolations(t *testing.T) {
	ok := []nd{
		{ID: 1, Code: "A", Set: shared.NestedSet{Left: 1, Right: 4}},
		{ID: 2, Parent: 1, Code: "B", Set: shared.NestedSet{Left: 2, Right: 3, Depth: 1}},
	}
	if v := Check(ok); len(v) != 0 {
		t.Fatalf("valid tree: %v", v)
	}
	bad := map[string][]nd{
		"gap":       {{ID: 1, Code: "A", Set: shared.NestedSet{Left: 1, Right: 2}}, {ID: 2, Code: "B", Set: shared.NestedSet{Left: 4, Right: 5}}},
		"duplicate": {{ID: 1, Code: "A", Set: shared.NestedSet{Left: 1, Right: 2}}, {ID: 2, Code: "B", Set: shared.NestedSet{Left: 1, Right: 4}}},
		"depth":     {ok[0], {ID: 2, Parent: 1, Code: "B", Set: shared.NestedSet{Left: 2, Right: 3, Depth: 5}}},
		"order":     {{ID: 1, Code: "B", Set: shared.NestedSet{Left: 1, Right: 2}}, {ID: 2, Code: "A", Set: shared.NestedSet{Left: 3, Right: 4}}},
		"orphan":    {{ID: 2, Parent: 9, Code: "B", Set: shared.NestedSet{Left: 1, Right: 2, Depth: 1}}},
	}
	for name, nodes := range bad {
		if len(Check(nodes)) == 0 {
			t.Errorf("%s: violation not found", name)
		}
	}
}

func TestRebuildErrors(t *testing.T) {
	if _, err := Rebuild([]nd{{ID: 1, Parent: 7, Code: "A"}}); err == nil {
		t.Error("missing parent")
	}
	if _, err := Rebuild([]nd{{ID: 1, Parent: 2, Code: "A"}, {ID: 2, Parent: 1, Code: "B"}}); err == nil {
		t.Error("cycle")
	}
}
