# Domain layer

Pure Go, stdlib only (+ own subpackages). No `database/sql`, driver, `gen/...`, `net/http`, other layers (`internal/archtest` enforces it with `go list -deps`). Unit tests here never touch a DB.

## Bounded contexts

| Package | Contents | Details |
|---|---|---|
| `shared` | named types, domain errors, `Clock` (`SystemClock`, `FixedClock`), `Allocate`, `MulDiv` | below |
| `shared/tree` | nested-sets math and invariant check (`tree.Check`) | `chart/README.md` |
| `catalog` | Commodity, Warehouse, Counterparty, counterparty kinds | `internal/api/jsonrpc/README.md` (Dictionary) |
| `chart` | Account aggregate, AccountTree, SystemAccounts, `AutoAccounts`, `CodeTemplate` | `chart/README.md` |
| `ledger` | Transaction aggregate (+ Posting), Valuation, `PostingService`, `AverageCost` | `ledger/README.md` |
| `pricing` | Price, `PriceBook` (price on a date) | `internal/api/jsonrpc/README.md` (Price) |
| `period` | Period aggregate, sequence rules, closing | `period/README.md` |
| `settings` | Settings aggregate, typed getters (`Separator()`, `BaseCommodity()`) | `internal/api/jsonrpc/README.md` (Settings) |
| `operations` | pure builders `Xxx(env, in) (ledger.Draft, error)` | `operations/README.md` |
| `export` | export types, `Source` (dictionaries as slices, `Transactions` as `iter.Seq2`), `Writer`/`Writers`/`Registry`, `Sink`/`SinkFile`, path validation, value formatting | below |
| `dict` | enum value constants mirrored from lookup tables | `internal/infra/sqlite/README.md` |

Rules: aggregates guard invariants, fields unexported, change only via methods (`ledger.NewTransaction` cannot return an unbalanced transaction). One repository per aggregate: interface here, implementation in `infra/sqlite`. Reports are not domain: `app/queries` → `infra/sqlite/readmodel`.

## Strict typing (`shared`)

Every concept has its own type; primitives are allowed only in infra row I/O and generated proto code.

- IDs: `AccountID, CommodityID, CounterpartyID, WarehouseID, TransactionID, PostingID, PeriodID, PriceID`.
- Numbers: `Quantity` (minor units of the account's commodity, `postings.qty`), `Amount` (minor units of base currency, `postings.value`), `Scale` (0..9), `LineNo`. `Quantity` and `Amount` never mix without a domain function (`AmountOfBase(q)` for base-currency accounts, valuation).
- Dates: `Date` (int32 YYYYMMDD, real calendar date), `DateTime` (int64 YYYYMMDDhhmmss, local server time).
- Texts: `Code, FullCode, Separator, Name, Description, Memo, IdempotencyKey, Warning`, `OperationParams` (opaque JSON of a draft, see ledger).
- Enums (values = lookup-table rows, constant per value): `AccountType, AccountRole, CommodityKind, TransactionKind, OperationType, PeriodStatus, SystemAccountCode`; `SettingKey`/`SettingValueType` are Go-only (settings are columns, no lookup tables).
- Constructors validate: `ParseDate`, `ParseDateTime`, `NewCode`, `NewSeparator`. Methods: `Date.AddDays/Before`, `DateTime.Date`, `Quantity/Amount.Add/Sub/Neg` (overflow-checked), `FullCode.Append/Parent/Codes/Display`, `ParseDisplayCode`, `Format(Quantity, Scale)`.
- `MulDiv(v, num, den)` — `math/big`, half away from zero; int64 overflow → `OVERFLOW`.
- `Allocate(total, weights)` — shares truncated toward zero, the whole rounding remainder goes to the line with the largest weight (first on ties); weights ≥ 0, sum > 0.
- Domain types do not implement `sql.Scanner`/`driver.Valuer`.

## Codes

`shared.Code`: non-empty, no surrounding whitespace, length ≤ 64, no `|`. Account codes additionally must not contain the current display separator. Codes are unique within a dictionary (accounts: within the parent group) and may be changed via `Update`; all references are by `id`. Any dictionary item is fetchable by `id` or `code`.

## Domain errors

Sentinel errors named as API error names (`internal/api/jsonrpc/README.md` has the code table): `NOT_FOUND, VALIDATION, PERIOD_CLOSED, UNBALANCED, INSUFFICIENT_QTY, NO_PRICE, CONFLICT, NOT_INITIALIZED, OVERFLOW, ACCOUNT_CLOSED, PERIOD_CLOSING, IMMUTABLE, COMMODITY_MISMATCH, INVALID_CODE, INVALID_SEPARATOR, TREE_CONFLICT, EXPORT_WRITE_FAILED`. `VALIDATION` carries `details.field` (and `reason` where useful).

## Application layer (`internal/app`)

- `commands` (writes) run in `UnitOfWork.Do` — one `BEGIN IMMEDIATE` transaction per command; `View` for reads. `app.Repositories` gives repositories bound to the connection; `app.Ledger(r)` builds `ledger.Repositories`.
- `app.RequireInit` at the start of every scenario returns `NOT_INITIALIZED` before `System.Init`, except `Ping`, `Version`, `Init`, `Settings.List`, `Settings.Get`, `Dictionary.ListKinds`.
- No `database/sql`, no `gen/...`. Time only via `shared.Clock`.

## Export (`export`)

- `Source` lives inside one read transaction: `Info` (DB part: schema version, language, base currency, range; the query adds `AppVersion`, `ExportedAt`, `FormatVersion`), `Dictionaries` (all accounts by `lft`, commodities, warehouses, counterparties, counterparty kinds, periods, enum tables `export.KindTables`), `Transactions` (stream `date, id`, postings by `line_no`, drafts without postings; `PeriodID` = stored one for `closing`, else the period containing the date; an error is the last element).
- `Writer.Write(ctx, io.Writer, Source)` knows nothing about files or zip; formats are registered in `internal/server` into an `export.Registry`; an unregistered format → `VALIDATION` (`reason=NOT_SUPPORTED`). Writers must check `ctx.Err()` per transaction.
- `Sink.Create(path)` returns a `SinkFile` (`Write`, `Commit`, `Abort`); nothing is published before `Commit`. A missing directory is `*DirMissingError` (`errors.Is(err, ErrDirMissing)`) → `VALIDATION`; other sink errors → `EXPORT_WRITE_FAILED`. Implementations: `infra/export/osfs` (`<path>.tmp`, `Sync` + rename), `infra/export/memsink` (tests).
- `ValidatePath(path, format, zip)` is pure (absolute, extension by format or `.zip`); `ZipEntryName`; value helpers `Decimal`/`QtyString`/`ValueString` (decimal string by scale, no float), `DateString`, `DateTimeString`, `DateTimeISOString` (empty for 0).
