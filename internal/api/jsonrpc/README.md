# api/jsonrpc — adapters of generated servers

Implements `gen/ledger/v1/*_jsonrpc.pb.go` interfaces: proto → domain types with validation, one `app/commands` or `app/queries` call, domain errors → JSON-RPC codes. No `database/sql`. Runtime (`Registry`, `Handler`, `Client`, batch) is `internal/platform/jsonrpc`; HTTP wiring `internal/server`. Recipe for new methods: skill `add-rpc`.

## Transport

- `POST /rpc`, method `<Service without "Service">.<Rpc>` (`Operation.Salary`). `params` — object only (protojson of the request, `UseProtoNames`); missing = empty message; array or unknown field → `-32602`. `result` — protojson with `UseProtoNames`, `EmitUnpopulated`. int64 emitted as strings, accepted as strings or numbers.
- Notifications run without a response; an all-notification batch → HTTP 204; batches processed sequentially. Request without `jsonrpc:"2.0"` or non-string `method` → `-32600` (answered even without `id`). `GET /rpc` → 405, `GET /healthz` → `ok`.
- Any non-`*jsonrpc.Error` from a handler → `-32603` (details only in the log). Desktop without an open DB → `-32000`, `data.name = "NO_DB"`.
- Contract methods not implemented yet → `-32603` with `data.name = "NOT_IMPLEMENTED"`, `data.details.method`.

## Error codes

`error.data = {"name": <NAME>, "details": {...}}`; standard `-32700 -32600 -32601 -32602 -32603`. App codes are declared in `internal/platform/jsonrpc/errors.go` (`NewAppError`):

| code | name | when |
|---|---|---|
| -32001 | NOT_FOUND | object not found |
| -32002 | VALIDATION | bad input (`details.field`, `reason`) |
| -32003 | PERIOD_CLOSED | date in a closed period |
| -32004 | UNBALANCED | `SUM(value) ≠ 0` |
| -32005 | INSUFFICIENT_QTY | write-off above balance |
| -32006 | NO_PRICE | no price on the date |
| -32007 | CONFLICT | duplicate, object in use, period order |
| -32008 | NOT_INITIALIZED | `System.Init` not called |
| -32009 | OVERFLOW | int64 overflow |
| -32010 | ACCOUNT_CLOSED | account closed on the date |
| -32011 | PERIOD_CLOSING | period being closed |
| -32012 | IMMUTABLE | immutable data (`POSTING_IMMUTABLE`, `TXN_DATE_IMMUTABLE`, readonly setting, closing txn…) |
| -32013 | COMMODITY_MISMATCH | commodity mismatch |
| -32014 | INVALID_CODE | empty code, `|`/separator in code, duplicate in group |
| -32015 | INVALID_SEPARATOR | bad `account_separator` |
| -32016 | TREE_CONFLICT | delete node with children, move into own subtree, parent of other type |
| -32017 | EXPORT_WRITE_FAILED | export file could not be written (no space, no permission, sink failure) |

## Method semantics not covered by domain READMEs

**System.** `Ping` → time; `Version` → build version (`server.Config.Version`, `-ldflags -X main.version=…`) and schema version. `Init {language (RU_ru default), base_code, base_name, base_unit, base_scale, account_separator, create_default_chart}` — once (`CONFLICT` on repeat), all-or-nothing; base commodity has kind `currency`; `base_unit` defaults to `base_code`; separator applied before the chart is created; seeds lookups/settings/chart in the DB language. `RecalculateBalances`, `CheckIntegrity`, `RebuildTree` — see `internal/infra/sqlite/README.md`.

**Settings.** Keys: `account_separator` (char, default `:`, editable), `base_commodity_id` (readonly, set by Init), `initialized_at` (readonly), `data_language` (readonly, language of initial data from Init), `date_format` (string, default `DD.MM.YYYY`: one each of `YYYY|YY`, `MM|M`, `DD|D`, other non-letter/digit chars are literals) and `time_format` (default `HH:mm:ss`: hour `HH|H|hh|h` and minute `mm|m` required, second `ss|s` and `A|a` at most once); invalid pattern → `VALIDATION`; both are also `System.Init` params (`date_format`, `time_format`, empty = default); `SettingItem` has no name — the UI names keys by `setting.<key>`; the frontend formats and parses dates by them. `Set` validates by `value_type` (`bool` stored `true`/`false`; `char` one symbol), readonly → `IMMUTABLE`. Changing the separator checks literals of all purpose templates (`INVALID_SEPARATOR`); account codes are checked by a trigger; `display_code` changes, `full_code` does not. `ListAccountTemplates`, `SetAccountTemplates` (unset fields unchanged, `clear_group_templates`), `PreviewAccountCode {purpose_kind, purpose_id, commodity_id}` → rendered codes/names without creating accounts.

**Dictionary.** `ListKinds {table}` → `{code, name, sort_order, extra}`; `extra` = other columns as text (`account_roles`: `type`; `operation_types`: `kind`…), for `account_roles` the code is `role`. Commodities `code, name, kind, unit, scale, default_expense_account_id, is_active, note` (`scale` frozen once postings or prices exist); warehouses `code, name, is_active, note`; counterparties `code, name, kind_id, is_active, note`, filters `kind_id`, `query`, `active_only`. Create always makes an active item; `Update*` — `optional` fields, unset unchanged, `default_expense_account_id = 0` clears; returns `regenerated_accounts[]`. `query` — case-sensitive substring of code or name (`instr`). No deletion, only `is_active=0`. Counterparty kinds: `ListCounterpartyKinds` (alphabetical, case-insensitive), `Create/Update/DeleteCounterpartyKind`; duplicate name (case-insensitive) → `CONFLICT`, deleting a used kind → `CONFLICT` (`reason=KIND_IN_USE`), unknown → `NOT_FOUND`.

**Price.** `Set` — upsert by (commodity, date); commodity must exist (`NOT_FOUND`), base currency → `VALIDATION`; `qty > 0`, `value ≥ 0`, date required. `Get` — last price `≤ date` or `NO_PRICE`. `List` by commodity and date (`commodity_id = 0` = all). `Delete` missing → `NOT_FOUND`. `Convert` — `round(qty × value / price.qty)`; base currency → `value = qty`, empty price.

**Export.** `Export {date_from, date_to, format (json|csv|ods), path, zip}` → `{path, transactions, bytes_written, info}`. All operations with `date` in `[date_from, date_to]` (any kind/type, drafts included) plus all dictionaries are read in one read transaction and written by the server to `path` through `export.Sink`; content never goes through RPC. `date_from ≤ date_to`; `path` absolute, extension by format (`.json|.csv|.ods`), `.zip` when `zip=true` (the archive holds one file `<name without .zip>.<ext of format>`); a bad range/format/path or a missing directory → `VALIDATION` (`details.field`); a format without a registered writer → `VALIDATION` (`field=format`, `reason=NOT_SUPPORTED`); I/O failure (create, write, commit) → `EXPORT_WRITE_FAILED`. Write is atomic: `<path>.tmp` + rename on success, removed on error or context cancel, the previous file stays untouched. `bytes_written` = size of the final file (archive when zipped). Security: the server writes to a client-given path — acceptable because the desktop is one process without a port and `ledgerd` listens on `127.0.0.1` only. Writers are registered in `internal/server` (`export.Registry`), see `internal/domain/export`.

**Account, Transaction, Operation, Period, Report** — `internal/domain/chart`, `ledger`, `operations`, `period` READMEs and `internal/infra/sqlite/readmodel/README.md`.
