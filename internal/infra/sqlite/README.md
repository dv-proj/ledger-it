# infra/sqlite — storage

`modernc.org/sqlite` (no cgo), `database/sql`, hand-written SQL, no ORM. Imports domain and app interfaces, never `gen/...`. The schema itself (every table and column commented) is in `migrations/*.sql` — read it there, not here.

## Connection and transactions

- `Open(ctx, path, opts...)`: PRAGMAs in DSN (`_pragma`): `foreign_keys=ON`, `journal_mode=DELETE` (default; also returns a DB left in WAL) or `WAL` with `WithWAL(true)`, `busy_timeout=5000`; `SetMaxOpenConns(1)`; applies missing migrations. `precheckFile` rejects non-SQLite files (`ErrNotLedgerDB`) and newer schemas before the driver writes anything.
- `OpenMemory(ctx, template)` — test DB in memory (one connection without lifetime limit, same PRAGMAs except WAL, same migrations); `Serialize` makes a template image. Every call is an independent DB.
- `UnitOfWork` holds one `sql.Conn`, sends `BEGIN IMMEDIATE` (`Do`) / `BEGIN` (`View`) and `COMMIT`/`ROLLBACK`; repositories get the connection via `app.Repositories`.

## Migrations and versions

- Embedded `migrations/NNNN_name.sql`, applied by `PRAGMA user_version`, each file in its own `BEGIN IMMEDIATE` together with `user_version` and a `foreign_key_check`. The runner switches `foreign_keys` off for the file (table rebuilds) and checks `foreign_key_check` before COMMIT. Recipe: skill `add-migration`.
- Released migrations are never edited (the only exception was the one-off cleanup of 2026-10-28 that removed seed `INSERT`s).
- **Migrations hold schema only, no `INSERT INTO`** (exception: `INSERT … SELECT` that moves rows of existing DBs during a rebuild, as in `0003`). All reference rows — lookup tables, settings, system codes, purpose kinds with templates, default chart — are written by `System.Init` from Go (`seed.go`, texts `internal/datatext`) in the DB language chosen on creation.
- `user_version` newer than the app's latest migration → `ErrNewerDB`, file untouched. Older → migrated. App and schema versions are shown to the user (`System.Version`).
- History: `0001` init; `0002`/`0003` counterparty kinds become an editable table `counterparty_kinds(id AUTOINCREMENT, name UNIQUE)` with `counterparties.kind_id`; `0004` drafts (`transactions.is_draft`, `params`); `0005` `settings` becomes a single row with a column per setting, `setting_keys`/`setting_value_types` dropped.

## Schema conventions

- Surrogate keys `INTEGER PRIMARY KEY AUTOINCREMENT`; dates/times `INTEGER` (YYYYMMDD / YYYYMMDDhhmmss); flags `INTEGER` 0/1; money and qty `INTEGER` minor units.
- Enums are lookup tables with a text PK + FK (never `CHECK IN`): `account_types` (+`normal_sign`), `account_roles` (PK `role,type`; `group` exists for all five types), `commodity_kinds`, `transaction_kinds`, `operation_types` (+default `kind`), `period_statuses`, `system_account_codes` (+role/type/is_group), `account_purpose_kinds` (+templates; only template columns change via API). Go constants mirror them (`internal/domain/dict`); `TestEnumConstantsMatchDemoDB` compares.
- `counterparty_kinds` is not an enum but an editable dictionary (deviation from the original spec): seven default kinds created by `System.Init` (`dict.CounterpartyKinds`, ids 1–7), no `is_system`, any can be deleted if unused.
- `accounts.balance_qty/balance_value` — current balance incl. future dates, maintained by triggers; `System.RecalculateBalances` rebuilds them and returns differences.
- Unique partial indexes: inventory leaf per (warehouse, commodity); debt leaf per (role, counterparty, commodity); purpose per (kind, id). `lft/rgt` deliberately not unique.

## Triggers and error mapping

`RAISE(ABORT,'<CODE>')` texts are mapped in `errors.go` to the domain error with the same name / group:

- postings: insert updates balances, delete rolls back; update → `POSTING_IMMUTABLE`; insert checks `ACCOUNT_IS_GROUP`, `COMMODITY_MISMATCH`, `DATE_MISMATCH`, `ACCOUNT_CLOSED`, `PERIOD_CLOSED`, `TXN_IS_DRAFT`;
- transactions: insert/update/delete in a closed period → `PERIOD_CLOSED`; date/kind/type immutable for posted ones (`TXN_DATE_IMMUTABLE`, `TXN_KIND_IMMUTABLE` → `IMMUTABLE`), `DRAFT_HAS_POSTINGS`;
- settings: one row (`id = 1`, written by `System.Init`), every setting is a column (`account_separator`, `base_commodity_id`, `initialized_at`, `data_language`, `date_format`, `time_format`); keys, value types, defaults and readonly flags are Go (`dict.SettingKeys`), no lookup tables; `account_separator` one char, not `|`, not whitespace, absent from account codes → `INVALID_SEPARATOR`; accounts: code containing the separator → `INVALID_CODE`.
- Constraint violations: duplicate account code in a group / `full_code` → `INVALID_CODE`; duplicate dictionary `code`/`name` and other UNIQUE → `CONFLICT`; FK, NOT NULL, CHECK → `VALIDATION`.
- `PERIOD_CLOSING` is checked in `txnRepo.Insert` (`guardClosing`), not by a trigger.

## Maintenance

- `System.CheckIntegrity`: nested sets and `full_code` (`tree.Check`), unbalanced transactions or with < 2 postings (drafts excluded), `qty ≠ value` in base currency, balance mismatches, postings on groups, `purpose_id` pointing nowhere, period issues (`internal/domain/period/README.md`).
- `System.RebuildTree` recomputes `lft/rgt/depth/full_code` from `parent_id` and code order.

## Tests

Tests on the demo DB live in the external package `sqlite_test` (import cycle otherwise) and use `testdb.DB(t, lang)`; an empty memory DB only for init/migration/trigger checks. Migrations are tested in memory (`TestMigrateMemory/NewerDB/OlderDB`, `TestMigrateCounterpartyKinds*`); driver behaviour (WAL, corruption, restart) is not tested; file DBs only in `TestOpenNotSQLite`.
