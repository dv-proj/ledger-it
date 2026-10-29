# Ledger It

Desktop home-accounting application: double-entry bookkeeping for money, goods, property and debts in any number of currencies and units.

- Backend: Go (module `github.com/dv-proj/ledger-it`), SQLite (`modernc.org/sqlite`, no cgo), DDD layers.
- API: JSON-RPC 2.0 over HTTP (`POST /rpc`), contract in Protobuf (`api/proto/ledger/v1`), transport code generated.
- UI: Wails v2 + Vue 3 / TypeScript; the UI talks to the same JSON-RPC API in-process (no network port).
- Interface languages: Russian (`RU_ru`, default) and English (`EN_us`).

Russian version: [README.ru_ru.md](README.ru_ru.md).

## Accounting model

- Every economic event is a **transaction** of two or more **postings**. All postings (money and goods) live in one table.
- An **account** is kept in one **commodity**: currency, goods, property or security.
- A posting has two numbers: `qty` — quantity in minor units of the account's commodity (cents, grams, pieces); `value` — book value in minor units of the **base currency**. For every transaction `SUM(value) = 0`; for base-currency accounts `qty = value`.
- Signs: `+` debit (assets, expenses grow), `−` credit (liabilities, income, equity grow). Accounts of any type may be in any commodity: an income, expense or equity account in a non-base commodity keeps its quantity in that commodity and its value in base (it is posted against an account of the same commodity or with an explicit quantity); reports sum `value`.
- Money and quantities are `int64` minor units, never floats. Rounding is half away from zero; overflow is an error.
- Formats: date `YYYYMMDD`, date-time `YYYYMMDDhhmmss`, price = "`qty` minor units of commodity cost `value` minor units of base currency" (1 USD = 96.00 RUB → `qty=100, value=9600`).

### Valuation (core rule)

For a posting on a non-base-currency account:

1. **Decrease** of a position — average cost: all of it → `value = −V`; part → `round(V × qty / Q)`; more than the balance → `INSUFFICIENT_QTY`.
2. **Increase** — first of: explicit `value`; "carry value" from another line of the same operation (e.g. currency exchange); market price on or before the date (`NO_PRICE` if none).
3. A non-zero remainder is posted to a system account of the operation (FX gain/loss, sale gain/loss, …).

Known limitation: posting back-dated before existing write-offs does not recompute their cost; the response carries warning `BACKDATED_BEFORE_WRITE_OFFS`.

## Features

- **Chart of accounts** — a tree (nested sets) with codes, full codes `ASSET|MONEY|CARD` and a configurable display separator (`ASSET:MONEY:CARD`). Accounts have type, role, commodity, optional warehouse/counterparty. A default chart (in the DB language) is created on initialization.
- **Automatic accounts** — inventory accounts per (warehouse, commodity) and debt accounts per (role, counterparty, commodity) are created on first use by editable code/name templates; they follow renames of the warehouse/counterparty/commodity unless edited by hand.
- **Dictionaries** — commodities, warehouses, counterparties, counterparty kinds (editable); deactivation instead of deletion.
- **Prices** — price per commodity and date, conversion helper.
- **Business operations** (each supports `dry_run` and an idempotency key): opening balance, salary, other income, transfer, currency exchange, debts (give, collect, take, repay, write off), deposits (put, withdraw, interest), loans (receive, payment split into principal/interest/fee, interest accrual), purchase of goods and services (with immediate consumption, payment in foreign currency or by credit card), consumption, stock transfer, sale, inventory count, revaluation (one account or all).
- **Manual transactions**, header edit, delete, reversal.
- **Drafts** — a document can be saved without posting ("Save") and posted later; a posted document can be unposted back to a draft. Drafts have no postings and do not affect balances or reports.
- **Periods** — consecutive periods without gaps; closing revalues currencies (optionally), zeroes income/expense into retained earnings and stores balance snapshots; only the last closed period can be reopened. Closed periods are read-only.
- **Reports** — balances (current or as of a date), trial balance, account ledger, stock, consumption, income & expense, by counterparty, net worth (book or market).
- **Maintenance** — balance recalculation, integrity check, tree rebuild; schema version check (a newer DB is never opened by an older app).
- **Desktop UI** — tabs (chart of accounts, journal, dictionaries, prices, periods, reports), document dialogs, unified input controls with quick "+ Add" in pick lists, resizable dialogs and columns remembered between runs, a floating "Command history" window with the JSON-RPC log, test database creation from the menu.

## Running

```bash
make install-task
```

```bash
task install
```

```bash
task dev
```

- `task build` — desktop build (Linux needs cgo, GTK3 and WebKit2GTK 4.1 dev packages; build tag `webkit2_41`).
- `task run:server` — headless JSON-RPC server on `127.0.0.1:8080` (`-addr`/`LEDGER_ADDR`, `-db`/`LEDGER_DB`); `GET /healthz` → `ok`.
- `task db:test` — create the test database `tmp/test.ledger` (also: menu "File → Create test database…").
- `task test`, `task vet`, `task gen` (code generation), `task lint:proto`.

Example call:

```bash
curl -s localhost:8080/rpc -d '{"jsonrpc":"2.0","id":1,"method":"System.Version"}'
```

int64 values are returned as JSON strings and accepted as strings or numbers. The full method list with descriptions is `gen/openrpc.json`.

## Documentation map

| Topic | Where |
|---|---|
| Rules for contributors and agents | `AGENTS.md` (+ `frontend/AGENTS.md`, `internal/desktop/AGENTS.md`) |
| Domain: types, contexts, errors | `internal/domain/README.md` |
| Chart of accounts, auto-accounts, templates | `internal/domain/chart/README.md` |
| Posting engine, transactions, drafts | `internal/domain/ledger/README.md` |
| Business operations and their postings | `internal/domain/operations/README.md` |
| Periods and closing | `internal/domain/period/README.md` |
| SQLite schema, triggers, migrations | `internal/infra/sqlite/README.md` |
| Reports | `internal/infra/sqlite/readmodel/README.md` |
| JSON-RPC transport, errors, method semantics | `internal/api/jsonrpc/README.md` |
| Proto conventions and code generation | `api/README.md` |
| Test database and end-to-end scenario | `internal/demo/README.md` |
