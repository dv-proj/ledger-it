# AGENTS.md

This file provides guidance to Claude Code (claude.ai/code) and other agents working in this repository. It holds only the rules that apply everywhere; layer details live in nested `AGENTS.md` files (Claude Code reads a directory's `CLAUDE.md` → `AGENTS.md` when it works with files there; other agents should read the file of every layer they touch). Skills in `.claude/skills/` hold step-by-step recipes.

## Project

`ledger-it` is a desktop home-accounting app «Legder It»: Go (module `github.com/dv-proj/ledger-it`, Go 1.27) backend + Wails v2 (v2.16) + Vue 3/TypeScript (Vite) UI. It is a sibling of `~/proj/own-money` (same tooling, conventions and UI approach) but has its **own data model**.

**The specification is `tasks/TZ.md`** (Russian, the single source of truth for the domain, schema, API and acceptance criteria; `tasks/` is git-ignored but present locally). Read the sections relevant to your task before coding. Where this file deviates from the TZ, this file wins; every deviation is recorded in `docs/DECISIONS.md` (date, question, decision). When the TZ is ambiguous, pick the simplest option that does not contradict it and append it to `docs/DECISIONS.md`.

## Layout (TZ §2.3, adapted)

```
api/proto/ledger/v1/*.proto      # API contract (package ledger.v1)
buf.yaml, buf.gen.yaml           # codegen config (buf in ./bin, task install)
cmd/ledgerd/                     # headless JSON-RPC server (composition root #1), flag -demo builds the test DB
cmd/protoc-gen-go-jsonrpc/       # our protoc plugin: server interface, Register…, client, openrpc.json
gen/ledger/v1/                   # generated Go (committed, never edited or read by hand — read the .proto)
gen/openrpc.json                 # generated OpenRPC document
internal/domain/...              # DDD domain: shared (+shared/tree), catalog, chart, ledger, pricing, period, settings, operations
internal/app/{commands,queries}  # application layer, uow.go
internal/infra/sqlite/...        # repositories, readmodel, migrations (embed, PRAGMA user_version)
internal/api/jsonrpc/            # adapters of generated servers: proto ↔ domain, error mapping
internal/platform/jsonrpc/       # JSON-RPC 2.0 runtime: Registry, Handler, Client, batch
internal/server/                 # wires DB + app + api into an http.Handler (shared by ledgerd and the desktop app)
internal/demo/                   # test DB builder: TZ §9 scenario through the generated JSON-RPC clients
internal/desktop/                # Wails glue (window, menu, bound OS-only methods); composition root #2
main.go                          # Wails entry: embeds frontend/dist, calls desktop.Run
frontend/                        # Vue app; frontend/src/api/gen is generated TS (never edited/read by hand)
docs/DECISIONS.md                # decisions log
```

## Architecture rules (TZ §2.1–2.2 — mandatory)

- **DDD layers**, dependencies point inward only. Domain imports only stdlib (+ its own subpackages); app must not import `database/sql` or `gen/...`; infra must not import `gen/...`; api/jsonrpc must not import `database/sql`. A test (`internal/archtest`) enforces this with `go list -deps`; keep it green.
- **Strict typing**: every domain concept has its own named type (`shared.AccountID`, `shared.Quantity`, `shared.Amount`, `shared.Date`, `shared.Code`, …, TZ §2.2). Bare `int64`/`string` are allowed only in infra (row I/O) and generated proto code. Domain types do not implement `sql.Scanner`/`driver.Valuer`; infra converts explicitly.
- Money and quantities are `int64` minor units, **never float**. Rounding: half away from zero via `math/big`; int64 overflow → `OVERFLOW`.
- Aggregates guard their invariants; fields unexported; one repository per aggregate (interface in domain, implementation in infra). Reports are read-models (`app/queries` → `infra/sqlite/readmodel`, plain SQL).
- One SQLite transaction per command (`UnitOfWork`, `BEGIN IMMEDIATE`). Time only through `shared.Clock`.
- Schema changes **only by new migrations**; released migrations are never edited (skill `add-migration`) — единственное исключение: разовая чистка 2026-10-28 (вынос `INSERT` в код, см. DECISIONS). **Миграции содержат только схему; ни одного `INSERT INTO`**: все справочные и начальные строки (lookup-таблицы, настройки, коды системных счетов, план счетов) создаёт из кода `System.Init` на языке БД, выбранном при создании.
- **Контроль версий:** версия схемы = `PRAGMA user_version`. Приложение не открывает БД с более новой структурой (`ErrNewerDB`, без записи в файл) — старая программа с новой БД не работает; более старую БД мигрирует. Версия приложения и схемы показывается пользователю. Enum values are lookup tables with text PK + FK; Go constants mirror them and a test compares them with the seeded rows.
- SQLite: `modernc.org/sqlite` (no cgo), `database/sql`, hand-written SQL, no ORM. PRAGMAs `foreign_keys=ON`, `journal_mode=WAL`, `busy_timeout=5000`; `SetMaxOpenConns(1)`.
- `RAISE(ABORT,'<CODE>')` texts are mapped by infra to domain errors with the same name; api/jsonrpc maps domain errors to the codes of TZ §5.4 with `error.data = {"name": …, "details": …}`.
- Comments in Go code: short, in Russian or English consistently per file (prefer Russian, as in own-money). Log with `log/slog`.

## API (JSON-RPC 2.0, TZ §5–7)

- Contract: `api/proto/ledger/v1/*.proto`, `option go_package = "github.com/dv-proj/ledger-it/gen/ledger/v1;ledgerv1"`. Enums are `string` codes, ids/amounts `int64`, dates `int32` YYYYMMDD, date-time `int64`. Comment every service, rpc, message and field (comments go to `openrpc.json`). Recipe: skill `add-rpc`.
- Transport: `POST /rpc`, method `<Service without "Service">.<Rpc>`, params = protojson object (`UseProtoNames`, unknown fields → `-32602`, positional array → `-32602`), result = protojson with `UseProtoNames: true, EmitUnpopulated: true` (int64 emitted as strings, accepted as strings or numbers). Batches, notifications (all-notification batch → HTTP 204). `GET /healthz` → `ok`.
- Codegen: `task gen` (= `buf generate`), output committed; CI/acceptance: after `task gen` `git diff` is empty. `task lint:proto` = `buf lint`.
- Desktop app: the same `http.Handler` from `internal/server` serves `/rpc` inside Wails as `AssetServer.Handler` (Wails calls it for non-GET requests) — no network port. `cmd/ledgerd` serves it on `127.0.0.1:8080` (`-addr`/`LEDGER_ADDR`, `-db`/`LEDGER_DB`).
- Frontend calls data **only through the JSON-RPC API** (`frontend/src/api`); Wails bindings are only for OS/window actions (file dialogs, open/close DB, create test DB). All validation is on the API side.

## Test database

- `internal/demo.Build(ctx, clients)` runs the TZ §9 scenario (Init → dictionaries → accounts → operations 1–9) through the generated JSON-RPC clients and returns the created ids.
- `go run ./cmd/ledgerd -demo -db tmp/test.ledger` (task `db:test`) creates a fresh test DB file and exits. The desktop menu «Файл → Создать тестовую базу…» does the same.
- `internal/e2e` tests build the demo DB on a temp file and check every expected number of TZ §9; other API tests use their own temp DBs (`t.TempDir()`), never `:memory:` shared between tests.

- **Тесты берут данные из тестовой БД и работают в памяти.** `internal/testdb` строит БД `demo` один раз на процесс (образ `sqlite.Serialize`; «сегодня» `testdb.Today` = 2026-11-15, месяц сценария — октябрь 2026, период закрыт, ноябрь открыт) и выдаёт каждому тесту независимую копию в памяти: `testdb.DB(t, testdb.RU|EN)`, `testdb.Server(t, lang)` (клиенты + `*sql.DB`). В `server_test` — `newDemoEnv(t)`; пустая БД в памяти (`newEnv`, `sqlite.OpenMemory(ctx, nil)`, `openTemp`) — только для проверок инициализации, миграций, триггеров и ошибок на «чистом» состоянии. `server.Config.DB` принимает готовую БД (закрывает вызывающий). Файловые БД в тестах не используются (кроме проверки отказа открыть не-SQLite файл и `demo.BuildFileAt`); работа драйвера SQLite (WAL, порча файла, перезапуск) не тестируется; миграции тестируются на БД в памяти — код `Migrate` не зависит от способа подключения. В `infra/sqlite` тесты на тестовой БД лежат во внешнем пакете `sqlite_test` (иначе цикл импортов).

## Interface language (i18n)

- Два языка интерфейса: `RU_ru` (по умолчанию и fallback) и `EN_us`; выбор — «Файл → Язык» и в стартовом окне (открыть/создать/создать тестовую БД). Язык хранится в `state.json` (`language`); смена языка **всегда перезапускает** приложение (все ОС).
- Переводы только в `internal/i18n/locales/<код>.json` (плоский `"ключ": "текст"`, плейсхолдеры `{name}`), встроены в бинарь; тест `TestLocalesComplete` сверяет набор ключей с `RU_ru`. Пользовательский текст в Go и Vue **не хардкодится**. Названия пунктов языков (`RU_ru`, `EN_us`) не переводятся.
- Язык влияет **только на интерфейс**. Данные БД (названия, описания, настройки) смена языка не меняет и не переводит.
- Язык выбранный в диалоге создания БД определяет только начальное наполнение: настройки и «план счетов по умолчанию» (`System.Init`), а также данные тестовой БД.

## UI-контролы

- **Один тип значения — один контрол** (DRY): счёт, товар/валюта, контрагент, склад, вид, дата, сумма, количество и т.д. везде вводятся одним и тем же переиспользуемым компонентом; копировать разметку выбора/ввода в диалогах запрещено.
- **Кнопка добавления в списках:** каждый контрол выбора из списка (справочник или иной редактируемый набор) содержит внизу выпадающего списка кнопку «+ Добавить» (по одной на сущность), открывающую диалог создания элемента; созданный элемент сразу выбирается в поле. Кнопка не отнимает фокус у поля поиска, действие первой кнопки — Insert. Не показывается для перечислений, не редактируемых пользователем.
- **История команд** («Помощь → История команд»): отдельное (плавающее, не вкладка, не модальное) окно с журналом JSON-RPC — запросы и ответы, запись в конец, только чтение; кнопки «Очистить» и «Пауза/Продолжить». Журнал пишется в одном месте — клиенте `frontend/src/api`, в памяти до перезапуска (лимит записей).
- Иконки в меню/вкладках — только монохромные символы BMP (не emoji): emoji не отображаются в GTK/WSL.

## Тестовая база: описания

- В тестовой БД **у каждой операции, документа, строки и записи справочника/плана счетов заполнено описание** на выбранном языке: у документа — что делает операция в целом, у строки — что делает именно эта строка. Пустых описаний в `demo.Build` быть не должно; тест `internal/e2e` проверяет это.

## Commands

- `make install-task` — installs `task` into `./bin`; `task install` — dev tools into `./bin` (buf, protoc-gen-go, golangci-lint, wails, frontend npm deps incl. `ts-proto`).
- `task gen` — buf generate (Go + jsonrpc plugin + openrpc + TS); `task lint:proto` — buf lint.
- `task dev` / `task build` — Wails (needs `-tags webkit2_41`, cgo, GTK/WebKit dev packages); `task run:server` — `go run ./cmd/ledgerd`.
- `task db:test` — build the test DB `tmp/test.ledger`.
- `task test` — `go test ./...`; `task vet` — `go vet ./...`.
- **Agents run the compact variants:** `task test:q` (only failures + summary; `task test:q -- ./internal/infra/... -run '^TestX$'`) and `task lint:q`. Use the full output only to debug a single failing test.
- **Stage acceptance (TZ §8):** `task gen` gives no diff, `task lint:proto`, `go build ./...`, `go vet ./...`, `task test:q` all pass.

Comments/descriptions in Makefile, Taskfile and workflows are written in Russian.

## Lint config notes (`.golangci.pipeline.yaml`)

Strict golden config for golangci-lint v2 (copied from own-money): `lll` 140, `cyclop` 30 (package avg 10); `gen/`, `pkg/` are excluded; in `_test.go` `bodyclose, dupl, errcheck, funlen, goconst, gocognit, gosec, noctx, wrapcheck` are relaxed. Lint is desirable but not a stage gate; don't spend long on cosmetic lint issues.

## Git conventions

- Branch `feat/001-init`. **Commit messages on non-main branches start with `[<branch-name without path>]`**: `[001-init] stage 1: migrations and dictionaries` (check-commit.yml enforces it). TZ requires each stage to end with a commit `stage N: <кратко>`.
- Commit only the paths you own (`git add <paths>`, never `git add -A` while other agents work in the tree). Never rewrite history, never push.
- End commit messages with `Co-Authored-By: Claude <noreply@anthropic.com>`.

## .gitignore quirks

- Dotfiles/dot-dirs are ignored except `.git*`, `.github/`, `.*.yaml` and `.claude/settings.json` + `.claude/skills/`.
- Root-level `*.md` are ignored except `README*.md`, `PROJECT*.md`, `AGENTS.md`, `CLAUDE.md`; `docs/` is tracked.
- `tmp/`, `/tasks`, `/bin`, `*.ledger` are ignored.
