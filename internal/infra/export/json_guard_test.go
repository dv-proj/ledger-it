package export

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	ledgerv1 "github.com/dv-proj/ledger-it/gen/ledger/v1"
)

// Имена полей DTO совпадают с protojson-именами сообщений gen (кроме явно исключённых).
// gen импортирует только тест: archtest проверяет зависимости пакета без тестов.
func TestJSONDTOMatchesProto(t *testing.T) {
	cases := []struct {
		dto     any
		msg     protoreflect.ProtoMessage
		exclude []string
	}{
		{jsonInfo{}, &ledgerv1.ExportInfo{}, nil},
		{jsonTransaction{}, &ledgerv1.Transaction{}, nil},
		{jsonPosting{}, &ledgerv1.Posting{}, nil},
		{jsonAccount{}, &ledgerv1.Account{}, []string{"balanceQty", "balanceValue"}},
		{jsonCommodity{}, &ledgerv1.Commodity{}, nil},
		{jsonWarehouse{}, &ledgerv1.Warehouse{}, nil},
		{jsonCounterparty{}, &ledgerv1.Counterparty{}, nil},
		{jsonCounterpartyKind{}, &ledgerv1.CounterpartyKind{}, nil},
		{jsonPeriod{}, &ledgerv1.Period{}, nil},
		{jsonKindItem{}, &ledgerv1.KindItem{}, nil},
	}
	for _, c := range cases {
		desc := c.msg.ProtoReflect().Descriptor()
		want := map[string]protoreflect.Kind{}
		for i := 0; i < desc.Fields().Len(); i++ {
			f := desc.Fields().Get(i)
			want[f.JSONName()] = f.Kind()
		}
		for _, x := range c.exclude {
			delete(want, x)
		}
		got := map[string]bool{}
		rt := reflect.TypeOf(c.dto)
		for i := 0; i < rt.NumField(); i++ {
			name, opts, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
			got[name] = true
			kind, ok := want[name]
			if !ok {
				t.Errorf("%s: field %q not in %s", rt.Name(), name, desc.FullName())
				continue
			}
			// int64 в protojson — строка
			// (даты/моменты и decimal — строки по §1.5, не требуют ,string)
			ft := rt.Field(i).Type
			if ft.Kind() == reflect.Pointer && ft.Elem().Kind() == reflect.String {
				continue
			}
			if kind == protoreflect.Int64Kind && opts != "string" && ft.Kind() != reflect.String {
				t.Errorf("%s.%s: int64 needs ,string", rt.Name(), name)
			}
		}
		var missing []string
		for n := range want {
			if !got[n] {
				missing = append(missing, n)
			}
		}
		sort.Strings(missing)
		if len(missing) > 0 {
			t.Errorf("%s: missing fields vs %s: %v", rt.Name(), desc.FullName(), missing)
		}
	}
}
