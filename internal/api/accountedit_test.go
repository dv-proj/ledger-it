package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// accountJSON - счет в ответах создания и изменения.
type accountJSON struct {
	ID            int64  `json:"id,string"`
	Level         int    `json:"level"`
	ParentID      int64  `json:"parent_id,string"`
	HasChildren   bool   `json:"has_children"`
	Code          string `json:"code"`
	FullCode      string `json:"full_code"`
	KindID        string `json:"kind_id"`
	HasOperations bool   `json:"has_operations"`
}

type accountResultJSON struct {
	Account    *accountJSON `json:"account"`
	Violations []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func decodeAccountResult(t *testing.T, resp rpcResponse) accountResultJSON {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var res accountResultJSON
	if err := json.Unmarshal(resp.Result, &res); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	return res
}

// Создание, изменение, перенос и удаление счета через JSON-RPC поверх настоящей оболочки и БД.
func TestAccountEditWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(sh))

	if resp := env.call(ledgerpb.AccountServiceCreateAccountMethod, `{"code":"9"}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}

	root := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"code":"9","name":"Savings","currency_id":"USD","kind_id":"assets"}`))
	if root.Account == nil || root.Account.FullCode != "9" || root.Account.Level != 0 || root.Account.KindID != "assets" ||
		root.Violations == nil || len(root.Violations) != 0 {
		t.Fatalf("root = %+v", root)
	}
	child := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"parent_id":`+itoa64(root.Account.ID)+`,"code":"1","name":"Jar","currency_id":"USD"}`))
	if child.Account == nil || child.Account.FullCode != "9~1" || child.Account.ParentID != root.Account.ID || child.Account.Level != 1 {
		t.Fatalf("child = %+v", child)
	}
	bad := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"parent_id":`+itoa64(root.Account.ID)+`,"code":"1","name":"","currency_id":"ZZZ"}`))
	if bad.Account != nil || len(bad.Violations) != 3 || bad.Violations[0].Key != "error.account_name_required" ||
		bad.Violations[1].Key != "error.account_currency_unknown" || bad.Violations[1].Params["id"] != "ZZZ" ||
		bad.Violations[2].Key != "error.account_code_duplicate" || bad.Violations[2].Params["full_code"] != "9~1" {
		t.Errorf("violations = %+v", bad)
	}

	renamed := decodeAccountResult(t, env.call(ledgerpb.AccountServiceUpdateAccountMethod,
		`{"id":`+itoa64(root.Account.ID)+`,"account":{"code":"8","name":"Savings","currency_id":"USD"}}`))
	if renamed.Account == nil || renamed.Account.FullCode != "8" || !renamed.Account.HasChildren {
		t.Fatalf("renamed = %+v", renamed)
	}
	if resp := env.call(ledgerpb.AccountServiceUpdateAccountMethod, `{"id":99999,"account":{"code":"1","name":"N","currency_id":"USD"}}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "account not found") {
		t.Errorf("unknown account: error = %+v", resp.Error)
	}
	cycle := decodeAccountResult(t, env.call(ledgerpb.AccountServiceUpdateAccountMethod,
		`{"id":`+itoa64(root.Account.ID)+`,"account":{"parent_id":`+itoa64(child.Account.ID)+`,"code":"8","name":"S","currency_id":"USD"}}`))
	if cycle.Account != nil || len(cycle.Violations) != 1 || cycle.Violations[0].Key != "error.account_parent_cycle" {
		t.Errorf("cycle = %+v", cycle)
	}

	listed := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	var list struct {
		Accounts []accountJSON `json:"accounts"`
	}
	if err := json.Unmarshal(listed.Result, &list); err != nil {
		t.Fatal(err)
	}
	// Счета идут по коду: корень "8" меньше буквенных кодов плана и стоит первым, за ним его потомок.
	if first := list.Accounts[:2]; first[0].FullCode != "8" || first[0].Level != 0 || first[1].FullCode != "8~1" || first[1].Level != 1 {
		t.Errorf("first accounts = %+v", first)
	}

	del := func(id int64) []string {
		t.Helper()
		resp := env.call(ledgerpb.AccountServiceDeleteAccountMethod, `{"id":`+itoa64(id)+`}`)
		if resp.Error != nil {
			t.Fatalf("delete %d: %+v", id, resp.Error)
		}
		var res struct {
			Violations []struct {
				Field string `json:"field"`
				Key   string `json:"key"`
			} `json:"violations"`
		}
		if err := json.Unmarshal(resp.Result, &res); err != nil {
			t.Fatal(err)
		}
		var keys []string
		for _, v := range res.Violations {
			keys = append(keys, v.Field+":"+v.Key)
		}
		return keys
	}
	if got := del(root.Account.ID); len(got) != 1 || got[0] != "target_account_id:error.account_delete_target_required" {
		t.Errorf("delete group = %v", got)
	}
	if got := del(child.Account.ID); len(got) != 0 {
		t.Errorf("delete child = %v", got)
	}
	if got := del(root.Account.ID); len(got) != 0 {
		t.Errorf("delete root = %v", got)
	}
	if resp := env.call(ledgerpb.AccountServiceDeleteAccountMethod, `{"id":`+itoa64(root.Account.ID)+`}`); resp.Error == nil {
		t.Error("repeated delete: want an error")
	}
}
