---
name: add-rpc
description: Use when adding or changing a JSON-RPC method of ledger-it (api/proto/ledger/v1/*.proto → task gen → adapter in internal/api/jsonrpc → app command/query → domain → sqlite repo/readmodel → test → frontend via frontend/src/api), including request/response design and error mapping.
---

# Adding a JSON-RPC method (ledger-it)

Layers, inward dependencies only (see `AGENTS.md`): `api/proto` → `internal/api/jsonrpc` → `internal/app` → `internal/domain` ← `internal/infra/sqlite`.

1. **Proto** `api/proto/ledger/v1/<service>.proto` (package `ledger.v1`). Add the `rpc` with its own request and response messages. Comment every service, rpc, message and field (comments go into `gen/openrpc.json`). No HTTP annotations.
   - Request messages carry only what the server reads. Never reuse a response message (`Account`, `Operation`, …) as a request. Request-only fields (entered text, flags) never appear in responses; server-computed data is not sent by the client.
   - Types: enums are `string` codes, ids and amounts `int64`, dates `int32` YYYYMMDD, date-time `int64`. User-entered amounts go as text and are parsed on the server.
2. `task gen` — regenerates `gen/` (Go + jsonrpc plugin + openrpc) and `frontend/src/api/gen` (TS). Output is committed; never edit it by hand. Check: `task lint:proto` (buf lint) must pass.
3. **Adapter** `internal/api/jsonrpc`: on the service type implement the generated server interface. Convert proto → domain types with validation (bad input → invalid-params / validation error). Call one `internal/app/commands` or `internal/app/queries` function. Map domain errors to the codes of `internal/api/jsonrpc/README.md` with `error.data = {"name": <DomainErrorName>, "details": …}`. Must not import `database/sql` or `gen/...` beyond the generated types it implements.
4. **Application layer** `internal/app/commands` (write) or `internal/app/queries` (read):
   - A command runs inside `UnitOfWork` (one `BEGIN IMMEDIATE` transaction per command, `uow.go`). Load aggregates through their repository interfaces, call domain methods, save.
   - A query calls a read-model interface (implemented in `internal/infra/sqlite/readmodel`); no aggregates are needed for reports.
   - Time only through `shared.Clock`. App must not import `database/sql`.
5. **Domain** `internal/domain/<context>`: put the invariant in the aggregate (unexported fields, methods that guard rules), return sentinel domain errors (names in `internal/domain/README.md`). Use named types (`shared.AccountID`, `shared.Amount`, `shared.Date`, …), never bare `int64`/`string`. Domain imports only stdlib and its own subpackages.
6. **Infra** `internal/infra/sqlite`: repository (one per aggregate, interface declared in the domain) or readmodel (plain SQL). Convert rows explicitly (domain types do not implement `sql.Scanner`/`driver.Valuer`). If the new behaviour needs a schema change, use skill `add-migration` first. `RAISE(ABORT,'<CODE>')` texts are mapped here to domain errors with the same name.
7. **Test** JSON-RPC end to end in `internal/server`: `newDemoEnv(t)` / `testdb.Server(t, lang)` (in-memory copy of the demo DB) through the generated clients; an empty DB (`newEnv`) only for init/clean-state errors. Assert result and error code/`data.name`. Add domain/app unit tests for invariants. Iterate with `task test:q -- ./internal/server -run '^TestX$'`, then `task test:q`.
8. **Architecture**: `internal/archtest` must stay green (`task test:q -- ./internal/archtest`).
9. **Frontend**: the method appears automatically on the generated client in `frontend/src/api`. Call data only through that client (never Wails bindings for data; Wails is for OS/window actions only). Show failures from the error `data.name`/message. Run `task lint:q` if frontend lint is configured.
10. Record the method's non-obvious semantics (defaults, error cases) in the README of the affected layer (current state, short); add new user texts to every `internal/i18n/locales/*.json`.
