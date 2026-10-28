# API contract and code generation

## Proto conventions (`api/proto/ledger/v1`)

- Package `ledger.v1`, `option go_package = "github.com/dv-proj/ledger-it/gen/ledger/v1;ledgerv1"`. No HTTP annotations.
- ids and amounts `int64`; dates `int32` YYYYMMDD; date-time `int64` YYYYMMDDhhmmss. `0`/`""` = not set; `optional` where zero is a valid value (explicit `value`, `Update*` fields).
- Enums are `string` codes from lookup tables, never proto `enum`. Fields snake_case; JSON names = proto names.
- In operation requests `amount`/`qty` are in the account's units (`shared.Quantity`), `value` in base currency (`shared.Amount`).
- `Account` carries `code`, `full_code` (`|`), `display_code` (current separator), `parent_id`, `depth`, `lft`, `rgt`.
- `OpBase {date, counterparty_id, description, idempotency_key, dry_run, line_memos[] (memos by posting order, last one repeats; explicit line memo wins), draft_id, save_draft}` — common fields of every document; `TransactionResponse {transaction, warnings[], replayed}`.
- Comment every service, rpc, message and field — comments become `gen/openrpc.json`.
- `buf lint`: category `STANDARD` minus `RPC_REQUEST_RESPONSE_UNIQUE`, `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME` (shared `Empty`, `IdRequest`, `TransactionResponse`).

## Generation (`task gen` = `buf generate`)

- `protoc-gen-go` → `gen/ledger/v1`; own plugin `cmd/protoc-gen-go-jsonrpc` (built into `bin/` first) → `*_jsonrpc.pb.go` per service: `XxxServiceServer` interface, `RegisterXxxService(*jsonrpc.Registry, srv)`, `XxxServiceClient`; plus `gen/openrpc.json`.
- OpenRPC 1.2.6: by-name params, `params[0].name`/`result.name` = message name, `components.schemas` from all messages with field comments, int64 as `string/int64`; deterministic output.
- TS: `ts-proto` → `frontend/src/api/gen`, options `forceLong=string` (int64 as `string`, same as JSON), `snakeToCamel=false`, `outputEncodeMethods=false`, `outputPartialMethods=false`, `outputServices=generic-definitions`, `useOptionals=none`, `esModuleInterop=true`, `outputJsonMethods=true` (needed so `XxxServiceDefinition` compiles; the client uses `toJSON`/`fromJSON`).
- Output is committed and never edited or read by hand; after `task gen` `git diff` must be empty.
