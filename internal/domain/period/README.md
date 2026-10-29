# period — periods and closing

- Periods are consecutive without overlaps or gaps; any length. First period — any dates; next: `date_from = last.date_to + 1`. Status `open` → `closing` (exists only inside the `Close` DB transaction) → `closed`.
- After closing, transactions with `date ≤ date_to` of any closed period cannot be created, changed or deleted (triggers, `PERIOD_CLOSED`). Corrections — reversal in an open period.
- Errors: gap/overlap, closing while a previous period is not closed or not `open`, `Reopen` of not-last-closed or not-closed, `Delete` of not-last or not-open → `CONFLICT`; `date_to < date_from` → `VALIDATION`; draft dated ≤ `date_to` → `CONFLICT` (`PERIOD_HAS_DRAFTS`).

## API

`period.proto` (added beyond the original contract): `Create, Generate, List, Close, Reopen, Delete`. `Period.closing_txn_id` is filled in `List` and `Close`. `Generate {start, unit: day|week|month, step (0 = 1), count 1..1000}` joins the series to the last period like `Create`; months count from `start` (`start + i·step` months, day truncated to month length), contiguous.

## Close (one DB transaction)

1. Previous periods closed, this one `open` → set `closing`.
2. If `revalue_currencies`: `RevalueAll(date_to)` through `Operations.postTx` in the same transaction (kinds `closing`/`revaluation` are allowed in a `closing` period; others → `PERIOD_CLOSING`, checked by `txnRepo.Insert`/`guardClosing`).
3. For each `income`/`expense` account with non-zero balance on `date_to`: line `−balance` (qty in the account commodity, so a non-base income/expense account gets `−qty / −value`); plus `retained_earnings` line with the opposite sum in base (omitted when it is 0; a non-base `retained_earnings` account → `COMMODITY_MISMATCH`, `RETAINED_EARNINGS_NOT_BASE`). Equity accounts in any commodity are not closed. `kind=closing`, `operation_type=period_closing`, `date=date_to`, `period_id`. All zero → no closing transaction (snapshots still written).
4. `balance_snapshots` for all non-group accounts (zeros included) on `date_to`, after closing.
5. `closed`, `closed_at = now`.

`Reopen` (last closed only): `open`, delete its closing transaction and snapshots; the revaluation transaction stays (ordinary transaction inside a now open period).

## Balance on a date

Snapshot of the last closed period with `date_to ≤ d` + postings in `(date_to, d]` (`readmodel.BalanceAt`/`balanceExpr`; used by `Report.Balances(as_of)` and by the engine's `BalanceAt`).

## Integrity issues (`System.CheckIntegrity`)

`PERIOD_GAP`, `PERIOD_STUCK_CLOSING`, `CLOSING_TXN_INVALID` (closing without period / not in a closed period / not on `date_to` / wrong type / more than one per period / `period_id` on non-closing), `CLOSING_RESULT_NOT_ZERO`, `SNAPSHOT_MISMATCH` (snapshot differs from postings, or exists for a non-closed period). Queries live in `infra/sqlite/period_repo.go` and register into `issueQueries` via `init()`.
