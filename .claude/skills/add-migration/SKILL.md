---
name: add-migration
description: Use when changing the SQLite schema of ledger-it — a new migration file in internal/infra/sqlite/migrations (new table, column, index, trigger, lookup table for an enum field, table rebuild), its Go enum constants, and its test on a filled DB.
---

# Adding a migration (ledger-it)

Migrations are SQL files embedded into the binary and applied by `PRAGMA user_version` (no goose).

1. **Never modify a released migration.** A DB file on a user's disk already has its version stamped, so the change would silently never apply. Create the next file `internal/infra/sqlite/migrations/NNNN_<name>.sql` (`ls` the directory for the last number; four digits, no gaps). Each file is one step; the runner applies files with a number above `user_version` in one transaction and then sets `user_version`.
2. **Comment every table and every column** with SQL `--` comments, so the schema can be understood from the migration alone. Comment indexes and triggers too when their purpose is not obvious.
3. Conventions:
   - Money and quantities `INTEGER` in minor units; dates `INTEGER` YYYYMMDD; date-time `INTEGER` YYYYMMDDhhmmss. Never floats.
   - Entity/document keys: `id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT` (ids are never reused).
   - **Enum = lookup table**: a text field with a fixed set of values is a foreign key to `<table>_<field>` with a text PK and a `name` column (comment it). **No `INSERT INTO` in migrations**: rows are written by `System.Init` from Go (`internal/infra/sqlite/seed.go`, texts in `internal/datatext`); a new value = a new row there (+ an upgrade path for existing DBs if needed). Only `INSERT … SELECT` moving rows during a table rebuild is allowed. Never `CHECK (x IN (...))`.
   - **Go constants**: every enum value gets a Go constant in `internal/domain/dict` (or the matching domain package); `TestEnumConstantsMatchDemoDB` compares them with the seeded rows.
   - Foreign keys are always declared (`foreign_keys=ON` is set on every connection).
   - Business rule guards in SQL: `CREATE TRIGGER … BEFORE INSERT/UPDATE … BEGIN SELECT RAISE(ABORT, '<CODE>'); END;`. `<CODE>` is an upper-case key that infra maps (`errors.go`) to a domain error and api/jsonrpc to a code (`internal/api/jsonrpc/README.md`). Do not reuse a code with another meaning.
4. **When SQLite cannot alter in place** (changing a `CHECK`, a foreign key, a column constraint), rebuild the table:
   1. drop triggers of other tables that reference it (otherwise the final `RENAME` fails the schema check);
   2. create `<table>_new` with the final definition (keep the column comments);
   3. copy the rows;
   4. carry the `AUTOINCREMENT` counter over (`sqlite_sequence`), so ids of deleted rows are never reused;
   5. drop the old table (its own triggers go with it), rename `<table>_new` to `<table>`;
   6. recreate indexes and all dropped triggers.
   If other tables reference the rebuilt table by foreign key, use SQLite's 12-step procedure: `PRAGMA foreign_keys` has no effect inside a transaction, so the migration runner must handle it, and `PRAGMA foreign_key_check` must be empty before commit.
5. **Test on a filled DB in memory** (`internal/infra/sqlite`, see `TestMigrateCounterpartyKindsID`): `openMemoryRaw`/`OpenMemory`, `MigrateTo(previous)`, insert representative rows through SQL, run the new migration, then check the data survived and new constraints/triggers reject bad input with the expected `RAISE` code. No file DBs. Run `task test:q -- ./internal/infra/sqlite -run '^TestX$'`, then `task test:q`.
6. Update `internal/infra/sqlite/README.md` (migration history line, triggers/codes) and the domain README whose rule changed — current state, no history.
