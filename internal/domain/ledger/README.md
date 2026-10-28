# ledger — transactions and the posting engine

## Model

Transaction (header) + postings (entities inside the aggregate). `SUM(value) = 0`, ≥ 2 postings, base-currency lines `qty = value`. Postings are immutable (trigger); a change = delete + create, or reversal. `line_no` from 1; several lines on one account are allowed.

```go
type Line struct { AccountID; Qty; Value *Amount /*nil = compute*/; CarryFromLine LineNo /*take −value of that line*/; CounterpartyID; Memo }
type Draft struct { Date; Kind; OperationType; CounterpartyID; Description; IdempotencyKey; Lines []Line; BalanceTo, BalanceToLoss SystemAccountCode }
func (s *PostingService) Post(ctx, r ledger.Repositories, d Draft, dryRun bool) (ledger.Result, error) // Result{Transaction, Warnings, Replayed}
```

`ledger.Repositories` = journal, accounts, balance-at-date reader, PriceBook, system codes (built by `app.Ledger(r)`).

## Valuation order

Lines are resolved iteratively:

- base currency and explicit `value` — immediately;
- a **decrease** (`qty × Q < 0`, `Q`,`V` = balance on the date incl. postings with `date ≤ d` and previous lines of this draft) — when all previous lines of the same account are known: `|qty| > |Q|` → `INSUFFICIENT_QTY`; `|qty| = |Q|` → `−V`; else `round(V × qty / Q)`. So receipt and write-off in one operation give exact `−value`. Explicit `value` or carry on a decreasing line → `VALIDATION`;
- **carry** — when the source line (may come later) is known; unresolvable chain → `VALIDATION`;
- **market** — last price `≤ date`, `round(qty × price.value / price.qty)`; none → `NO_PRICE`.
- Zero balance: a line against the account's normal side (asset to minus, liability to plus) on a non-base commodity is a decrease → `INSUFFICIENT_QTY`; other lines at `Q = 0` are increases (first currency credit is valued at market).
- Non-base `income`/`expense`/`equity` line with `qty = 0`: `qty = −qty` of its carry source when that line's account has the same commodity; otherwise (explicit value only, carry from another commodity) → `COMMODITY_MISMATCH` (`NON_BASE_QTY_REQUIRED`). For asset/liability `qty = 0` is a revaluation. Then it is valued like any non-base line (an increase: value/carry/market; a decrease: average cost); `value` stays in base, so reports sum it as usual.
- Base-currency lines: `qty ≠ 0` → `value = qty` (explicit different value → `VALIDATION`, carry ignored); `qty = 0` with explicit value or carry → `qty = value` (used for the counter line on `opening_equity` / result accounts).

## Balancing and checks

- Remainder line `value = −SUM`: `< 0` (income) → `BalanceTo`, `> 0` → `BalanceToLoss`; one code set → used for both signs; both empty → `UNBALANCED`. Balancing account must be base currency.
- No account → `VALIDATION` (`field=account_id`); group → `VALIDATION` (`reason=ACCOUNT_IS_GROUP`); `closed_on < date` → `ACCOUNT_CLOSED`; any account type may be in any commodity; empty line (`qty = value = 0`) → `VALIDATION`.
- Warnings (deduplicated, also on `dry_run`): `BACKDATED_BEFORE_WRITE_OFFS` — a non-base account has later postings reducing the position (`qty < 0` for assets/expenses, `> 0` otherwise); `NEGATIVE_MONEY_BALANCE` — a `cash`/`bank` account debited by the operation is `< 0` on the date after it.
- Idempotency: a repeated `idempotency_key` returns the stored transaction with `replayed=true` without comparing params, checked before building the draft. `dry_run` returns the computed transaction with `id = 0`.
- `AverageCost` — the same average-cost rule for scenarios that must know a write-off value in advance (Purchase).

## Transaction.* semantics

- `Create`: `kind` ∈ {`regular`, `adjustment`} (`""` = regular), `operation_type = manual`, no auto-balancing.
- `Get` → `Transaction`; `List` → `{items, total}`, filters `date_from, date_to, account_id, counterparty_id, operation_type, kind, page`, order `date DESC, id DESC`, postings only with `include_postings`.
- `UpdateHeader`: optional fields, unset = unchanged, `counterparty_id = 0` clears.
- `Delete`: postings deleted explicitly (trigger rolls balances back); `closing` → `IMMUTABLE` (`reason=CLOSING_TXN`, removed only by `Period.Reopen`); a reversed transaction → `CONFLICT` (delete the reversal first).
- `Reverse {id, date, description}`: new `kind=reversal`, lines with exact negated qty/value, `reverses_txn_id = id`; `date = 0` → today, default description «Сторно #id»; second reversal → `CONFLICT`; reversing `closing` → `IMMUTABLE`; supports `idempotency_key`/`dry_run`; no valuation, no `INSUFFICIENT_QTY`.

## Drafts (migration 0004)

- `transactions.is_draft` (0/1) and `params` — JSON `{"method": "<Service>.<Rpc>", "params": {…}}`, the original document request without `dry_run/save_draft/draft_id/idempotency_key`; written by the API adapter, stored opaquely as `shared.OperationParams`.
- A draft has no postings (triggers `TXN_IS_DRAFT`, `DRAFT_HAS_POSTINGS`), so balances and reports ignore it. Its date, kind and type may change, but not into a closed period.
- `OpBase.save_draft` ("Save"): the builder validates input (may create auto-accounts), no postings. `OpBase.draft_id`: post/overwrite that draft keeping id, creation time and previous idempotency key unless a new one is given.
- `Transaction.Unpost`: removes postings, keeps the transaction as a draft; `closing` and reversal → `IMMUTABLE`, reversed → `CONFLICT`. Transactions without stored params (created before 0004) get params of a manual `Transaction.Create` built from their postings with explicit `value`.
- A period with a draft dated ≤ `date_to` cannot be closed (`CONFLICT`, `reason=PERIOD_HAS_DRAFTS`). `CheckIntegrity` does not flag drafts as transactions without postings.
