package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gojuno/minimock/v3"

	"github.com/dv-proj/ledger-it/internal/api/ledgerpb"
	"github.com/dv-proj/ledger-it/internal/appstate"
	"github.com/dv-proj/ledger-it/internal/database"
	"github.com/dv-proj/ledger-it/internal/jsonrpc"
	"github.com/dv-proj/ledger-it/internal/ledger"
	"github.com/dv-proj/ledger-it/internal/shell"
)

// counterpartyEnv - JSON-RPC сервер сервиса контрагентов с моком оболочки.
type counterpartyEnv struct {
	*testEnv
	shell *CounterpartyShellMock
}

func newCounterpartyEnv(t *testing.T) *counterpartyEnv {
	t.Helper()
	mock := NewCounterpartyShellMock(minimock.NewController(t))
	env := newTestEnv(t)
	ledgerpb.RegisterCounterpartyServiceServer(env.rpc, NewCounterpartyService(mock))
	return &counterpartyEnv{testEnv: env, shell: mock}
}

// counterpartyJSON - контрагент в ответах API.
type counterpartyJSON struct {
	ID            int64  `json:"id,string"`
	Level         int    `json:"level"`
	HasChildren   bool   `json:"has_children"`
	ParentID      int64  `json:"parent_id,string"`
	Code          string `json:"code"`
	FullCode      string `json:"full_code"`
	Name          string `json:"name"`
	HasOperations bool   `json:"has_operations"`
}

type counterpartyResultJSON struct {
	Counterparty *counterpartyJSON `json:"counterparty"`
	Violations   []struct {
		Field  string            `json:"field"`
		Key    string            `json:"key"`
		Params map[string]string `json:"params"`
	} `json:"violations"`
}

func decodeCounterpartyResult(t *testing.T, resp rpcResponse) counterpartyResultJSON {
	t.Helper()
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var res counterpartyResultJSON
	if err := json.Unmarshal(resp.Result, &res); err != nil {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	return res
}

func TestListCounterpartiesConvertsResult(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.ListCounterpartiesMock.Expect(minimock.AnyContext).Return([]ledger.Counterparty{
		{CounterpartyRow: ledger.CounterpartyRow{ID: 1, Lft: 1, Rgt: 4, Code: "P", FullCode: "P", Name: "Partners"}, HasChildren: true},
		{CounterpartyRow: ledger.CounterpartyRow{ID: 2, Lft: 2, Rgt: 3, Level: 1, Code: "L", FullCode: "P~L", Name: "Landlord",
			HasOperations: true}, ParentID: 1},
	}, nil)
	resp := env.call(ledgerpb.CounterpartyServiceListCounterpartiesMethod, `{}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	var got struct {
		Counterparties []counterpartyJSON `json:"counterparties"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Counterparties) != 2 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	if c := got.Counterparties[0]; c.ID != 1 || c.Level != 0 || !c.HasChildren || c.ParentID != 0 || c.FullCode != "P" || c.HasOperations {
		t.Errorf("group = %+v", c)
	}
	if c := got.Counterparties[1]; c.ID != 2 || c.Level != 1 || c.HasChildren || c.ParentID != 1 || c.Code != "L" ||
		c.FullCode != "P~L" || c.Name != "Landlord" || !c.HasOperations {
		t.Errorf("leaf = %+v", c)
	}
}

func TestListCounterpartiesEmpty(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.ListCounterpartiesMock.Return(nil, nil)
	resp := env.call(ledgerpb.CounterpartyServiceListCounterpartiesMethod, `{}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"counterparties":[]`) {
		t.Errorf("result = %s, error = %+v", resp.Result, resp.Error)
	}
}

func TestCreateCounterpartyConvertsInputAndResult(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.CreateCounterpartyMock.Expect(minimock.AnyContext, ledger.CounterpartyInput{Parent: 4, Code: "L", Name: "Landlord"}).
		Return(ledger.Counterparty{CounterpartyRow: ledger.CounterpartyRow{ID: 9, Level: 1, Code: "L", FullCode: "P~L", Name: "Landlord"},
			ParentID: 4}, nil, nil)
	got := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod,
		`{"parent_id":4,"code":"L","name":"Landlord"}`))
	if got.Counterparty == nil || got.Counterparty.ID != 9 || got.Counterparty.ParentID != 4 || got.Counterparty.FullCode != "P~L" ||
		got.Violations == nil || len(got.Violations) != 0 {
		t.Errorf("result = %+v", got)
	}
}

func TestCounterpartyViolationsInResult(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.CreateCounterpartyMock.Return(ledger.Counterparty{}, []ledger.Violation{
		ledger.CounterpartyCodeDuplicate("code", "P~L"), ledger.CounterpartyNameRequired()}, nil)
	got := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod, `{"code":"L"}`))
	if got.Counterparty != nil || len(got.Violations) != 2 || got.Violations[0].Key != "error.counterparty_code_duplicate" ||
		got.Violations[0].Params["full_code"] != "P~L" || got.Violations[1].Field != "name" {
		t.Errorf("result = %+v", got)
	}
}

func TestUpdateCounterparty(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.UpdateCounterpartyMock.Expect(minimock.AnyContext, 5, ledger.CounterpartyInput{Parent: 2, Code: "X", Name: "Ex"}).
		Return(ledger.Counterparty{CounterpartyRow: ledger.CounterpartyRow{ID: 5, Code: "X"}}, nil, nil)
	resp := env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod,
		`{"id":5,"counterparty":{"parent_id":2,"code":"X","name":"Ex"}}`)
	if resp.Error != nil || !strings.Contains(string(resp.Result), `"id":"5"`) {
		t.Errorf("result = %s, error = %+v", resp.Result, resp.Error)
	}
	// Без значений контрагента запрос некорректен.
	if resp = env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod, `{"id":5}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeInvalidParams {
		t.Errorf("without counterparty: error = %+v", resp.Error)
	}
	// Неизвестный id - ошибка.
	env = newCounterpartyEnv(t)
	env.shell.UpdateCounterpartyMock.Return(ledger.Counterparty{}, nil, database.ErrCounterpartyNotFound)
	if resp = env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod, `{"id":99,"counterparty":{}}`); resp.Error == nil ||
		resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "counterparty not found") {
		t.Errorf("unknown id: error = %+v", resp.Error)
	}
}

func TestDeleteCounterparty(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.DeleteCounterpartyMock.Expect(minimock.AnyContext, 3).Return([]ledger.Violation{
		ledger.CounterpartyHasChildren(3), ledger.CounterpartyHasOperations(3)}, nil)
	resp := env.call(ledgerpb.CounterpartyServiceDeleteCounterpartyMethod, `{"id":3}`)
	var got struct {
		Violations []struct {
			Field string `json:"field"`
			Key   string `json:"key"`
		} `json:"violations"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Violations) != 2 || got.Violations[0].Field != "id" ||
		got.Violations[0].Key != "error.counterparty_has_children" || got.Violations[1].Key != "error.counterparty_has_operations" {
		t.Errorf("result = %s, err = %v", resp.Result, err)
	}
	env = newCounterpartyEnv(t)
	env.shell.DeleteCounterpartyMock.Return(nil, nil)
	if resp = env.call(ledgerpb.CounterpartyServiceDeleteCounterpartyMethod, `{"id":4}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"violations":[]`) {
		t.Errorf("success: result = %s, error = %+v", resp.Result, resp.Error)
	}
}

func TestCounterpartyErrors(t *testing.T) {
	env := newCounterpartyEnv(t)
	env.shell.ListCounterpartiesMock.Return(nil, database.ErrNoDatabase)
	env.shell.CreateCounterpartyMock.Return(ledger.Counterparty{}, nil, database.ErrNoDatabase)
	env.shell.UpdateCounterpartyMock.Return(ledger.Counterparty{}, nil, database.ErrNoDatabase)
	env.shell.DeleteCounterpartyMock.Return(nil, database.ErrNoDatabase)
	for method, params := range map[string]string{
		ledgerpb.CounterpartyServiceListCounterpartiesMethod: `{}`,
		ledgerpb.CounterpartyServiceCreateCounterpartyMethod: `{}`,
		ledgerpb.CounterpartyServiceUpdateCounterpartyMethod: `{"id":1,"counterparty":{}}`,
		ledgerpb.CounterpartyServiceDeleteCounterpartyMethod: `{"id":1}`,
	} {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeApplication || !strings.Contains(resp.Error.Message, "no database is open") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}

func TestAccountCounterpartyRequirementConversion(t *testing.T) {
	for _, tt := range []struct {
		json string
		want ledger.CounterpartyRequirement
	}{
		{`"COUNTERPARTY_REQUIREMENT_UNSPECIFIED"`, ledger.RequirementInherit}, {`0`, ledger.RequirementInherit},
		{`"COUNTERPARTY_REQUIREMENT_YES"`, ledger.RequirementYes}, {`1`, ledger.RequirementYes},
		{`"COUNTERPARTY_REQUIREMENT_NO"`, ledger.RequirementNo}, {`2`, ledger.RequirementNo},
	} {
		env := newAccountEnv(t)
		env.accounts.CreateAccountMock.Expect(minimock.AnyContext, ledger.AccountInput{Code: "1", CounterpartyRequired: tt.want}).
			Return(ledger.Account{AccountRow: ledger.AccountRow{ID: 1, CounterpartyRequired: tt.want,
				CounterpartyRequiredEffective: tt.want == ledger.RequirementYes}}, nil, nil)
		resp := env.call(ledgerpb.AccountServiceCreateAccountMethod, `{"code":"1","counterparty_required":`+tt.json+`}`)
		if resp.Error != nil {
			t.Fatalf("%s: error = %+v", tt.json, resp.Error)
		}
		var got struct {
			Account struct {
				Required  string `json:"counterparty_required"`
				Effective bool   `json:"counterparty_required_effective"`
			} `json:"account"`
		}
		if err := json.Unmarshal(resp.Result, &got); err != nil {
			t.Fatal(err)
		}
		wantName := map[ledger.CounterpartyRequirement]string{ledger.RequirementInherit: "COUNTERPARTY_REQUIREMENT_UNSPECIFIED",
			ledger.RequirementYes: "COUNTERPARTY_REQUIREMENT_YES", ledger.RequirementNo: "COUNTERPARTY_REQUIREMENT_NO"}[tt.want]
		// Значение по умолчанию (INHERIT) в JSON может быть опущено.
		nameOK := got.Account.Required == wantName || (tt.want == ledger.RequirementInherit && got.Account.Required == "")
		if !nameOK || got.Account.Effective != (tt.want == ledger.RequirementYes) {
			t.Errorf("%s: account = %+v, want %s", tt.json, got.Account, wantName)
		}
	}
}

func TestAccountUnknownCounterpartyRequirement(t *testing.T) {
	env := newAccountEnv(t)
	for method, params := range map[string]string{
		ledgerpb.AccountServiceCreateAccountMethod: `{"code":"1","counterparty_required":7}`,
		ledgerpb.AccountServiceUpdateAccountMethod: `{"id":1,"account":{"counterparty_required":7}}`,
	} {
		resp := env.call(method, params)
		if resp.Error == nil || resp.Error.Code != jsonrpc.CodeInvalidParams || !strings.Contains(resp.Error.Message, "counterparty_required") {
			t.Errorf("%s: error = %+v", method, resp.Error)
		}
	}
}

func TestBatchCounterpartyConversion(t *testing.T) {
	env := newBatchEnv(t)
	env.batches.ListBatchesMock.Expect(minimock.AnyContext, ledger.BatchFilter{Counterparty: 6}).
		Return([]ledger.Batch{{ID: 3, Operation: ledger.Operation{ID: ledger.General}, Lines: []ledger.BatchLine{
			{ID: 1, AccountID: 4, Amount: 5, Counterparty: ledger.CounterpartyRef{ID: 6, FullCode: "P~L", Name: "Landlord"}},
			{ID: 2, AccountID: 5, Amount: -5}}}}, nil)
	resp := env.call(ledgerpb.BatchServiceListBatchesMethod, `{"counterparty_id":6}`)
	var got struct {
		Batches []struct {
			Lines []struct {
				Counterparty *struct {
					ID       int64  `json:"id,string"`
					FullCode string `json:"full_code"`
					Name     string `json:"name"`
				} `json:"counterparty"`
			} `json:"lines"`
		} `json:"batches"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil || len(got.Batches) != 1 || len(got.Batches[0].Lines) != 2 {
		t.Fatalf("result = %s, err = %v", resp.Result, err)
	}
	if c := got.Batches[0].Lines[0].Counterparty; c == nil || c.ID != 6 || c.FullCode != "P~L" || c.Name != "Landlord" {
		t.Errorf("line 0 counterparty = %+v", c)
	}
	if c := got.Batches[0].Lines[1].Counterparty; c != nil && c.ID != 0 {
		t.Errorf("line 1 counterparty = %+v, want empty", c)
	}

	env = newBatchEnv(t)
	want := ledger.BatchInput{DateTime: 20260315123045, Lines: []ledger.BatchLineInput{
		{AccountID: 4, Amount: 5, CounterpartyID: 6}, {AccountID: 5, Amount: -5}}}
	env.batches.SaveBatchMock.Expect(minimock.AnyContext, want).Return(storedBatch(), nil, nil)
	resp = env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"date_time":20260315123045,"lines":[`+
		`{"account_id":4,"amount":5,"counterparty_id":6},{"account_id":5,"amount":-5}]}`)
	if resp.Error != nil {
		t.Errorf("save: error = %+v", resp.Error)
	}
}

// Справочник, признак счета и контрагент в проводках через JSON-RPC поверх настоящей оболочки и БД.
func TestCounterpartiesWithRealShell(t *testing.T) {
	dir := t.TempDir()
	db := database.New()
	t.Cleanup(func() { _ = db.Close() })
	sh := shell.New(appstate.NewStore(filepath.Join(dir, "state.json")), db, appstate.Default(), "test",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	env := newEnvWith(t, NewDatabaseService(sh), nil)
	ledgerpb.RegisterCounterpartyServiceServer(env.rpc, NewCounterpartyService(sh))
	ledgerpb.RegisterAccountServiceServer(env.rpc, NewAccountService(sh))
	ledgerpb.RegisterBatchServiceServer(env.rpc, NewBatchService(sh))

	if resp := env.call(ledgerpb.CounterpartyServiceListCounterpartiesMethod, `{}`); resp.Error == nil ||
		!strings.Contains(resp.Error.Message, "no database is open") {
		t.Fatalf("without database: error = %+v", resp.Error)
	}
	params := strings.Replace(createReq, "/data/home", filepath.ToSlash(filepath.Join(dir, "home")), 1)
	if resp := env.call(ledgerpb.DatabaseServiceCreateDatabaseMethod, params); resp.Error != nil {
		t.Fatalf("create: %+v", resp.Error)
	}
	// БД создана с тестовыми данными: справочник содержит тестовых контрагентов.
	if resp := env.call(ledgerpb.CounterpartyServiceListCounterpartiesMethod, `{}`); resp.Error != nil ||
		!strings.Contains(string(resp.Result), `"full_code":"PARTNERS~LANDLORD"`) {
		t.Fatalf("test data list: %s, %+v", resp.Result, resp.Error)
	}
	group := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod, `{"code":"G","name":"Group"}`))
	leaf := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod,
		`{"parent_id":`+itoa64(group.Counterparty.ID)+`,"code":"L","name":"Leaf"}`))
	if leaf.Counterparty == nil || leaf.Counterparty.FullCode != "G~L" || leaf.Counterparty.Level != 1 {
		t.Fatalf("leaf = %+v", leaf)
	}
	if dup := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod,
		`{"parent_id":`+itoa64(group.Counterparty.ID)+`,"code":"L","name":"Again"}`)); dup.Counterparty != nil ||
		len(dup.Violations) != 1 || dup.Violations[0].Key != "error.counterparty_code_duplicate" || dup.Violations[0].Params["full_code"] != "G~L" {
		t.Errorf("duplicate = %+v", dup)
	}
	if cyc := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod,
		`{"id":`+itoa64(group.Counterparty.ID)+`,"counterparty":{"parent_id":`+itoa64(leaf.Counterparty.ID)+`,"code":"G","name":"Group"}}`)); len(cyc.Violations) != 1 ||
		cyc.Violations[0].Key != "error.counterparty_parent_cycle" {
		t.Errorf("cycle = %+v", cyc)
	}
	// Счета: признак на корне, его действующее значение у субсчета и торгового счета.
	root := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"code":"9","name":"Debtors","currency_id":"USD","kind_id":"assets","counterparty_required":"COUNTERPARTY_REQUIREMENT_YES"}`))
	sub := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"parent_id":`+itoa64(root.Account.ID)+`,"code":"1","name":"Jar","currency_id":"USD"}`))
	other := decodeAccountResult(t, env.call(ledgerpb.AccountServiceCreateAccountMethod,
		`{"code":"8","name":"Cash","currency_id":"USD","kind_id":"assets"}`))
	if root.Account == nil || sub.Account == nil || other.Account == nil {
		t.Fatalf("accounts: %+v %+v %+v", root, sub, other)
	}
	listed := env.call(ledgerpb.AccountServiceListAccountsMethod, `{}`)
	var accs struct {
		Accounts []struct {
			FullCode  string `json:"full_code"`
			Own       string `json:"counterparty_required"`
			Effective bool   `json:"counterparty_required_effective"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal(listed.Result, &accs); err != nil {
		t.Fatal(err)
	}
	eff := map[string]bool{}
	for _, a := range accs.Accounts {
		eff[a.FullCode] = a.Effective
	}
	if !eff["9"] || !eff["9~1"] || eff["8"] {
		t.Errorf("effective = %v", eff)
	}
	// Проводки: сохранение с контрагентом и проведение по правилам признака.
	line := func(account int64, amount int, cp int64) string {
		return `{"account_id":` + itoa64(account) + `,"amount":` + itoa64(int64(amount)) + `,"counterparty_id":` + itoa64(cp) + `}`
	}
	missing := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod,
		`{"date_time":20260301101500,"lines":[`+line(sub.Account.ID, 100, 0)+`,`+line(other.Account.ID, -100, 0)+`]}`))
	if missing.Batch == nil {
		t.Fatalf("save without counterparty: %+v", missing)
	}
	post := decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+itoa64(missing.Batch.ID)+`}`))
	if post.Batch != nil || len(post.Violations) != 1 || post.Violations[0].Key != "error.batch_counterparty_required" ||
		post.Violations[0].Field != "lines[0].counterparty_id" {
		t.Errorf("post without counterparty = %+v", post)
	}
	unknown := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod,
		`{"date_time":20260301101500,"lines":[`+line(sub.Account.ID, 100, 9999)+`]}`))
	if unknown.Batch != nil || len(unknown.Violations) != 1 || unknown.Violations[0].Key != "error.batch_counterparty_unknown" ||
		unknown.Violations[0].Params["id"] != "9999" {
		t.Errorf("unknown counterparty = %+v", unknown)
	}
	ok := decodeBatchResult(t, env.call(ledgerpb.BatchServiceSaveBatchMethod, `{"id":`+itoa64(missing.Batch.ID)+
		`,"date_time":20260301101500,"lines":[`+line(sub.Account.ID, 100, leaf.Counterparty.ID)+`,`+line(other.Account.ID, -100, 0)+`]}`))
	if ok.Batch == nil || ok.Batch.Lines[0].Counterparty == nil || ok.Batch.Lines[0].Counterparty.FullCode != "G~L" {
		t.Fatalf("save with counterparty = %+v", ok)
	}
	if post = decodeBatchResult(t, env.call(ledgerpb.BatchServicePostBatchMethod, `{"id":`+itoa64(missing.Batch.ID)+`}`)); post.Batch == nil || !post.Batch.Posted {
		t.Errorf("post with counterparty = %+v", post)
	}
	// Удаление использованного контрагента - нарушение; фильтр по группе находит операцию.
	del := env.call(ledgerpb.CounterpartyServiceDeleteCounterpartyMethod, `{"id":`+itoa64(leaf.Counterparty.ID)+`}`)
	if !strings.Contains(string(del.Result), "error.counterparty_has_operations") {
		t.Errorf("delete used = %s", del.Result)
	}
	list := env.call(ledgerpb.BatchServiceListBatchesMethod, `{"counterparty_id":`+itoa64(group.Counterparty.ID)+`}`)
	if !strings.Contains(string(list.Result), `"id":"`+itoa64(missing.Batch.ID)+`"`) {
		t.Errorf("filtered list = %s", list.Result)
	}
	none := env.call(ledgerpb.BatchServiceListBatchesMethod, `{"counterparty_id":9999}`)
	if !strings.Contains(string(none.Result), `"batches":[]`) {
		t.Errorf("unknown counterparty list = %s", none.Result)
	}
}

// Контрагент по умолчанию: вход переходит в домен, собственное и действующее значения - в ответ.
func TestAccountDefaultCounterpartyConversion(t *testing.T) {
	env := newAccountEnv(t)
	own := ledger.CounterpartyRef{ID: 5, FullCode: "P~L", Name: "Landlord"}
	eff := ledger.CounterpartyRef{ID: 6, FullCode: "P~F", Name: "Friend"}
	env.accounts.CreateAccountMock.Expect(minimock.AnyContext, ledger.AccountInput{Code: "1", DefaultCounterparty: 5}).
		Return(ledger.Account{AccountRow: ledger.AccountRow{ID: 1, DefaultCounterparty: own, DefaultCounterpartyEffective: eff}}, nil, nil)
	resp := env.call(ledgerpb.AccountServiceCreateAccountMethod, `{"code":"1","default_counterparty_id":5}`)
	if resp.Error != nil {
		t.Fatalf("error = %+v", resp.Error)
	}
	type ref struct {
		ID       string `json:"id"` // int64 в JSON - строка
		FullCode string `json:"full_code"`
		Name     string `json:"name"`
	}
	var got struct {
		Account struct {
			Own ref `json:"default_counterparty"`
			Eff ref `json:"default_counterparty_effective"`
		} `json:"account"`
	}
	if err := json.Unmarshal(resp.Result, &got); err != nil {
		t.Fatal(err)
	}
	if got.Account.Own.ID != "5" || got.Account.Own.FullCode != "P~L" || got.Account.Eff.ID != "6" || got.Account.Eff.Name != "Friend" {
		t.Errorf("account = %+v", got.Account)
	}
}

// Счет списания: значения входа попадают в сервис, собственный и действующий счета - в ответ.
func TestCounterpartyWriteoffAccountConversion(t *testing.T) {
	env := newCounterpartyEnv(t)
	own := ledger.AccountRef{ID: 7, FullCode: "1~20", Name: "Writeoff"}
	eff := ledger.AccountRef{ID: 8, FullCode: "1~30", Name: "Parent writeoff"}
	env.shell.CreateCounterpartyMock.Expect(minimock.AnyContext, ledger.CounterpartyInput{Code: "B", Name: "Buyer",
		IncomeAccount: 5, WriteoffAccount: 7}).
		Return(ledger.Counterparty{CounterpartyRow: ledger.CounterpartyRow{ID: 9, Code: "B", FullCode: "B", Name: "Buyer",
			WriteoffAccount: own, WriteoffAccountEffective: own, IncomeAccountEffective: eff}}, nil, nil)
	var got struct {
		Counterparty struct {
			IncomeAccountEffective   accountRefJSON `json:"income_account_effective"`
			WriteoffAccount          accountRefJSON `json:"writeoff_account"`
			WriteoffAccountEffective accountRefJSON `json:"writeoff_account_effective"`
		} `json:"counterparty"`
	}
	decodeResult(t, env.call(ledgerpb.CounterpartyServiceCreateCounterpartyMethod,
		`{"code":"B","name":"Buyer","income_account_id":5,"writeoff_account_id":7}`), &got)
	c := got.Counterparty
	if c.WriteoffAccount != (accountRefJSON{7, "1~20", "Writeoff"}) || c.WriteoffAccountEffective != c.WriteoffAccount ||
		c.IncomeAccountEffective.ID != 8 {
		t.Errorf("counterparty = %+v", c)
	}
	// Нарушения поля счета списания доходят до клиента.
	env.shell.UpdateCounterpartyMock.Return(ledger.Counterparty{}, []ledger.Violation{ledger.CounterpartyWriteoffAccountInvalid(3)}, nil)
	res := decodeCounterpartyResult(t, env.call(ledgerpb.CounterpartyServiceUpdateCounterpartyMethod,
		`{"id":9,"counterparty":{"code":"B","name":"Buyer","writeoff_account_id":3}}`))
	if res.Counterparty != nil || len(res.Violations) != 1 || res.Violations[0].Field != "writeoff_account_id" ||
		res.Violations[0].Key != "error.counterparty_writeoff_account_invalid" || res.Violations[0].Params["id"] != "3" {
		t.Errorf("result = %+v", res)
	}
}
