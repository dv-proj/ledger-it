package ledger

// treeParents для n узлов, упорядоченных по lft (обход в глубину), за один проход со стеком предков
// возвращает индекс родителя каждого узла (-1 у узла верхнего уровня).
func treeParents(n int, lft, rgt func(i int) int64) []int {
	parents := make([]int, n)
	var stack []int // предки текущего узла, ближайший - в конце
	for i := range n {
		for len(stack) > 0 && rgt(stack[len(stack)-1]) < lft(i) {
			stack = stack[:len(stack)-1]
		}
		parents[i] = -1
		if len(stack) > 0 {
			parents[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return parents
}
