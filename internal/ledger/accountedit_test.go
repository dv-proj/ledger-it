package ledger

import "testing"

// Перенос на верхний уровень или с него - нарушение поля parent_id; перенос в пределах уровня допустим.
func TestAccountTopLevelMove(t *testing.T) {
	for _, tt := range []struct {
		name      string
		cur, next AccountID
		want      bool
	}{
		{"root stays root", 0, 0, false},
		{"subaccount to another parent", 2, 3, false},
		{"root under a parent", 0, 3, true},
		{"subaccount to the top level", 2, 0, true},
	} {
		vs := AccountTopLevelMove(7, tt.cur, tt.next)
		if got := len(vs) > 0; got != tt.want {
			t.Errorf("%s: violations = %+v, want violation %v", tt.name, vs, tt.want)
		}
		if tt.want && (vs[0].Field != FieldAccountParent || vs[0].Key != KeyAccountTopLevelMove || vs[0].Message == "") {
			t.Errorf("%s: violation = %+v", tt.name, vs[0])
		}
	}
	if !IsTopLevelVirtual(0) || IsTopLevelVirtual(5) {
		t.Error("only top-level accounts are virtual by default")
	}
}
