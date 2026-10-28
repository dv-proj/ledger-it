# AGENTS.md

Rules that apply everywhere. Layer rules live in nested `AGENTS.md` (`frontend/`, `internal/desktop/`; Claude Code loads them via the nested `CLAUDE.md`), domain knowledge in layer `README.md` files, recipes in `.claude/skills/`. **Read only the README of the layer you touch.**

## Project

`ledger-it` «Ledger It» — desktop home accounting: Go (module `github.com/dv-proj/ledger-it`, Go 1.27) + SQLite + Wails v2.16 + Vue 3/TS (Vite). Sibling of `~/proj/own-money` (same tooling and UI approach), own data model. Functional overview: `README.en_en.md`.

| Need | Read |
|---|---|
| types, contexts, errors, app layer | `internal/domain/README.md` |
| chart, nested sets, auto-accounts | `internal/domain/chart/README.md` |
| posting engine, Transaction.*, drafts | `internal/domain/ledger/README.md` |
| business operations | `internal/domain/operations/README.md` |
| periods, closing | `internal/domain/period/README.md` |
| schema, triggers, migrations, seed | `internal/infra/sqlite/README.md` (+ `migrations/*.sql`) |
| reports | `internal/infra/sqlite/readmodel/README.md` |
| export (JSON/CSV/ODS) writers | `internal/infra/export/README.md` |
| transport, error codes, System/Settings/Dictionary/Price | `internal/api/jsonrpc/README.md` |
| proto conventions, codegen | `api/README.md` |
| test DB, e2e scenario, `testdb` | `internal/demo/README.md` |

**Decisions:** a new rule or an ambiguous choice (pick the simplest consistent option) is written as the current state into the README of the affected layer — short, no dates or history. There is no separate decisions log or spec.

## Layout

```
api/proto/ledger/v1/*.proto   # API contract (package ledger.v1)
cmd/ledgerd/                  # headless JSON-RPC server, -demo builds the test DB
cmd/protoc-gen-go-jsonrpc/    # protoc plugin: server iface, Register…, client, openrpc.json
gen/                          # generated Go + openrpc.json (committed; never edit or read — read the .proto)
internal/domain/...           # shared(+tree), catalog, chart, ledger, pricing, period, settings, operations, dict
internal/app/{commands,queries}, uow.go
internal/infra/sqlite/...     # repos, readmodel, migrations, seed
internal/api/jsonrpc/         # proto ↔ domain adapters, error mapping
internal/platform/jsonrpc/    # JSON-RPC 2.0 runtime
internal/server/              # DB + app + api → http.Handler (ledgerd and desktop)
internal/demo, testdb, e2e    # test DB builder, in-memory copies, scenario checks
internal/i18n, datatext       # UI translations; data texts per DB language
internal/desktop/, main.go    # Wails glue (composition root #2)
frontend/                     # Vue app; frontend/src/api/gen is generated (never edit or read)
```

## Architecture (mandatory)

- DDD, dependencies inward only: domain → stdlib only; app no `database/sql`/`gen`; infra no `gen`; api/jsonrpc no `database/sql`. `internal/archtest` enforces it.
- Strict typing: named domain types (`shared.AccountID`, `Quantity`, `Amount`, `Date`, `Code`…); bare `int64`/`string` only in infra row I/O and generated code.
- Money/qty `int64` minor units, never float; rounding half away from zero (`math/big`); overflow → `OVERFLOW`.
- Aggregates guard invariants, unexported fields, one repository per aggregate (interface in domain). Reports are read-models.
- One SQLite transaction per command (`UnitOfWork`, `BEGIN IMMEDIATE`). Time only through `shared.Clock`.
- Schema changes only by new migrations (skill `add-migration`); released migrations are never edited; **migrations contain schema only — no `INSERT INTO`**: reference rows come from `System.Init` in Go, in the DB language.
- Schema version = `PRAGMA user_version`; a newer DB is never opened (`ErrNewerDB`), an older one is migrated. Enums = lookup tables (text PK + FK) mirrored by Go constants and checked by a test.
- `RAISE(ABORT,'<CODE>')` → domain error of the same name (infra) → JSON-RPC code (api/jsonrpc).
- Go comments short, one language per file (prefer Russian). Log with `log/slog`.

## API

- Contract in `.proto`; comment every service/rpc/message/field. Recipe: skill `add-rpc`. Codegen `task gen` (committed; `git diff` empty after it).
- `POST /rpc`, method `<Service without "Service">.<Rpc>`, params = protojson object. Desktop serves the same handler as Wails `AssetServer.Handler` (no port); `cmd/ledgerd` on `127.0.0.1:8080`.
- Frontend reads/writes data **only through JSON-RPC** (`frontend/src/api`); Wails bindings only for OS/window actions. All validation is on the API side.

## i18n

- UI languages `RU_ru` (default, fallback) and `EN_us`; chosen in «File → Language» and the start window; stored in `state.json`; a change always restarts the app.
- Translations only in `internal/i18n/locales/<code>.json` (flat keys, `{name}` placeholders, `TestLocalesComplete`). No hard-coded user text in Go or Vue.
- The UI language never changes or translates DB data. The language picked when creating a DB defines only initial data (`System.Init`, test DB).

## Tests

- Tests use copies of the demo DB in memory (`internal/testdb`, details in `internal/demo/README.md`); empty memory DB only for init/migration/trigger/error checks on a clean state. No file DBs in tests (except non-SQLite file rejection and `demo.BuildFileAt`); driver behaviour is not tested.
- Every demo transaction/line/dictionary item has a description in the DB language (`internal/e2e` checks).

## Commands

- `make install-task`; `task install` (buf, protoc-gen-go, golangci-lint, wails, npm deps into `./bin`).
- `task gen`, `task lint:proto`, `task dev`/`task build` (cgo, GTK/WebKit, `-tags webkit2_41`), `task run:server`, `task db:test`, `task vet`.
- **Agents use compact output:** `task test:q` (`task test:q -- ./internal/x/... -run '^TestX$'`), `task lint:q`, `task build:q`, `task fe:check:q`, whole acceptance `task check:q` (skill `run-checks`); full output only to debug one test. A PreToolUse hook rejects raw `go test` without `-run`, `wails build`, frontend builds and `golangci-lint run`; append `# full-output` to bypass.
- Test DB contents: query via the API (`ledgerd -db tmp/test.ledger` + `curl`) or `sqlite3 -readonly tmp/test.ledger "<SQL> LIMIT …"`; never `Read` a `.ledger` file (binary, denied).
- Lint (`.golangci.pipeline.yaml`, `lll` 140, `cyclop` 30) is desirable, not a gate; skip cosmetic issues.
- Makefile/Taskfile/workflow comments in Russian.

## Git

- Branch `feat/001-init`; commit messages on non-main branches start with `[<branch without path>]` (check-commit.yml).
- Commit only your paths (`git add <paths>`, never `-A`). Never rewrite history, never push. End with `Co-Authored-By: Claude <noreply@anthropic.com>`.
- `.gitignore`: dotfiles ignored except `.git*`, `.github/`, `.*.yaml`, `.claude/settings.json`, `.claude/skills/`; root `*.md` ignored except `README*.md`, `PROJECT*.md`, `AGENTS.md`, `CLAUDE.md`; `tmp/`, `/tasks`, `/bin`, `*.ledger` ignored.
