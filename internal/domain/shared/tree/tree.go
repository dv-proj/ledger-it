package tree

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dv-proj/ledger-it/internal/domain/shared"
)

// Node — узел иерархического справочника; Parent — нулевое значение K у корня.
type Node[K comparable] struct {
	ID     K
	Parent K
	Code   shared.Code
	Set    shared.NestedSet
}

// Shift — сдвиг: у всех узлов lft >= From получают lft += Delta и rgt >= From получают rgt += Delta.
// Одной операцией выражаются открытие места (вставка), закрытие места (удаление) и сдвиги при перемещении.
type Shift struct {
	From, Delta int64
}

// Position возвращает lft нового узла с кодом code среди детей родителя и его глубину.
// siblings — прямые дети родителя (у корня — все корни), отсортированные по lft; узел exclude (перемещаемый) пропускается.
// parent == nil — вставка корня. Братья упорядочены по коду (бинарное сравнение).
func Position[K comparable](parent *shared.NestedSet, siblings []Node[K], code shared.Code, exclude K) (left int64, depth int32) {
	var last *Node[K]
	for i := range siblings {
		s := &siblings[i]
		if s.ID == exclude {
			continue
		}
		if s.Code > code {
			return s.Set.Left, s.Set.Depth
		}
		last = s
	}
	switch {
	case parent != nil:
		return parent.Right, parent.Depth + 1
	case last != nil:
		return last.Set.Right + 1, 0
	}
	return 1, 0
}

// InsertShift — освободить место под новый узел (2 позиции) в точке pos.
func InsertShift(pos int64) Shift { return Shift{From: pos, Delta: 2} }

// DeleteShift — закрыть место после удаления листа s.
func DeleteShift(s shared.NestedSet) Shift { return Shift{From: s.Right + 1, Delta: -2} }

// MovePlan — шаги перемещения поддерева. Порядок выполнения:
//  1. Detach: поддерево [Subtree.Left; Subtree.Right] выносится в отрицательную область (lft' = -rgt, rgt' = -lft);
//  2. Close: закрыть промежуток; 3. Open: открыть промежуток у нового места;
//  4. Attach: вернуть вынесенные узлы: lft = Offset - rgt', rgt = Offset - lft', depth += DepthDelta.
type MovePlan struct {
	Subtree    shared.NestedSet
	Close      Shift
	Open       Shift
	Offset     int64 // lft корня после возврата = Offset + Subtree.Left
	DepthDelta int32
	NewLeft    int64 // lft корня поддерева после перемещения
}

// PlanMove строит план перемещения поддерева; pos — результат Position (в исходной нумерации),
// newDepth — глубина корня поддерева на новом месте.
func PlanMove(subtree shared.NestedSet, pos int64, newDepth int32) MovePlan {
	w := subtree.Right - subtree.Left + 1
	p := pos
	if pos > subtree.Right { // после закрытия промежутка точка вставки сдвигается влево
		p = pos - w
	}
	return MovePlan{
		Subtree:    subtree,
		Close:      Shift{From: subtree.Right + 1, Delta: -w},
		Open:       Shift{From: p, Delta: w},
		Offset:     p - subtree.Left,
		DepthDelta: newDepth - subtree.Depth,
		NewLeft:    p,
	}
}

// Violation — нарушение инварианта nested sets.
type Violation[K comparable] struct {
	ID  K
	Msg string
}

// Check проверяет инварианты: lft/rgt образуют ряд 1..2N без пропусков и повторов; вложенность и глубина
// согласованы с parent; братья идут по возрастанию кода.
func Check[K comparable](nodes []Node[K]) []Violation[K] {
	var res []Violation[K]
	add := func(id K, format string, args ...any) {
		res = append(res, Violation[K]{id, fmt.Sprintf(format, args...)})
	}
	byID := checkBounds(nodes, add)
	children := checkParents(nodes, byID, add)
	checkSiblings(children, add)
	return res
}

type addViolation[K comparable] func(id K, format string, args ...any)

// checkBounds проверяет границы lft/rgt (диапазон, порядок, повторы) и возвращает узлы по id.
func checkBounds[K comparable](nodes []Node[K], add addViolation[K]) map[K]Node[K] {
	byID := make(map[K]Node[K], len(nodes))
	seen := make(map[int64]K, 2*len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
		if n.Set.Left >= n.Set.Right {
			add(n.ID, "lft %d >= rgt %d", n.Set.Left, n.Set.Right)
		}
		for _, v := range [2]int64{n.Set.Left, n.Set.Right} {
			if v < 1 || v > int64(2*len(nodes)) {
				add(n.ID, "bound %d is outside 1..%d", v, 2*len(nodes))
			} else if other, dup := seen[v]; dup {
				add(n.ID, "bound %d repeats (also node %v)", v, other)
			}
			seen[v] = n.ID
		}
	}
	return byID
}

// checkParents проверяет вложенность и глубину относительно родителя и группирует детей по родителю.
func checkParents[K comparable](nodes []Node[K], byID map[K]Node[K], add addViolation[K]) map[K][]Node[K] {
	var zero K
	children := map[K][]Node[K]{}
	for _, n := range nodes {
		switch p, ok := byID[n.Parent]; {
		case n.Parent == zero:
			if n.Set.Depth != 0 {
				add(n.ID, "root depth %d != 0", n.Set.Depth)
			}
		case !ok:
			add(n.ID, "parent %v is missing", n.Parent)
		default:
			if p.Set.Left >= n.Set.Left || n.Set.Right >= p.Set.Right {
				add(n.ID, "not nested in parent %v", n.Parent)
			}
			if n.Set.Depth != p.Set.Depth+1 {
				add(n.ID, "depth %d != parent depth %d + 1", n.Set.Depth, p.Set.Depth)
			}
		}
		children[n.Parent] = append(children[n.Parent], n)
	}
	return children
}

// checkSiblings проверяет порядок братьев по коду и отсутствие пересечений.
func checkSiblings[K comparable](children map[K][]Node[K], add addViolation[K]) {
	for parent, kids := range children {
		slices.SortFunc(kids, func(a, b Node[K]) int { return int(a.Set.Left - b.Set.Left) })
		for i := 1; i < len(kids); i++ {
			if kids[i-1].Code >= kids[i].Code {
				add(kids[i].ID, "siblings of %v are not ordered by code (%q, %q)", parent, kids[i-1].Code, kids[i].Code)
			}
			if kids[i-1].Set.Right >= kids[i].Set.Left {
				add(kids[i].ID, "overlaps previous sibling")
			}
		}
	}
}

// Rebuild пересчитывает lft/rgt/depth по parent и порядку кодов (лес: корни по коду подряд, нумерация с 1).
// Порядок результата совпадает с порядком входа. Висячий parent или цикл → TREE_CONFLICT.
func Rebuild[K comparable](nodes []Node[K]) ([]Node[K], error) {
	var zero K
	kids := map[K][]int{}
	ids := make(map[K]bool, len(nodes))
	for _, n := range nodes {
		ids[n.ID] = true
	}
	for i, n := range nodes {
		if n.Parent != zero && !ids[n.Parent] {
			return nil, shared.TreeConflict("node %v has a missing parent %v", n.ID, n.Parent).Reason("TREE_MISSING_PARENT")
		}
		kids[n.Parent] = append(kids[n.Parent], i)
	}
	for _, l := range kids {
		slices.SortFunc(l, func(a, b int) int { return strings.Compare(string(nodes[a].Code), string(nodes[b].Code)) })
	}
	res := slices.Clone(nodes)
	var counter int64
	done := 0
	var walk func(parent K, depth int32)
	walk = func(parent K, depth int32) {
		for _, i := range kids[parent] {
			counter++
			res[i].Set = shared.NestedSet{Left: counter, Depth: depth}
			done++
			walk(nodes[i].ID, depth+1)
			counter++
			res[i].Set.Right = counter
		}
	}
	walk(zero, 0)
	if done != len(nodes) {
		return nil, shared.TreeConflict("the tree has a cycle").Reason("TREE_CYCLE")
	}
	return res, nil
}
