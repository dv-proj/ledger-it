# readmodel — reports and read SQL

Plain SQL without aggregates (`app/queries` → here). Also holds the shared account columns/scanner used by repositories and the `Account.Tree` read model.

Common rules:
- Rows sorted by `lft`, carry `full_code`, `display_code`, `depth`. Group rollup (`rollup_groups`) via nested sets `lft BETWEEN g.lft AND g.rgt`; group quantities only when all leaves share one commodity, else 0; totals by leaves.
- Turnovers of income/expense exclude `closing` transactions unless `include_closing`; balances on a date include everything.
- Balance on a date: `BalanceAt`/`balanceExpr` = last closed snapshot with `date_to ≤ d` + postings `(date_to, d]`; `as_of = 0` → `accounts.balance_*`.
- Counterparty of a posting: `COALESCE(postings.counterparty_id, transactions.counterparty_id)`.
- Drafts have no postings, so they never appear.

| Report | Params → result | Notes |
|---|---|---|
| `Balances` | `as_of, account_ids[], roles[], include_zero` → rows `{account_id, qty, value, full_code, display_code, depth, commodity_id}` | leaves only, zero rows skipped unless `include_zero` |
| `TrialBalance` | `date_from, date_to, rollup_groups, include_closing` → opening / debit / credit / closing qty+value + value totals | opening = postings before `date_from`; closing = all up to `date_to` incl. closing, so `SUM(closing_value) = 0`; debit/credit = sums of positive/negative qty and value separately; zero rows skipped |
| `AccountLedger` | `account_id, date_from, date_to` → opening, rows `{txn_id, date, operation_type, counterparty, qty, value, running_qty, running_value, memo}`, closing | opening = postings `< date_from`; order `date, txn_id, line_no`; group → `VALIDATION` |
| `Stock` | `as_of, warehouse_id, commodity_kind` → `{warehouse_id, commodity_id, qty, value, avg_cost}` | accounts with `warehouse_id`, no zero rows, `avg_cost = round(value × 10^scale / qty)`, `as_of` via snapshots |
| `Consumption` | `date_from, date_to, warehouse_id, commodity_id` → `{commodity_id, warehouse_id, qty, value}` | negative postings on inventory accounts in `consumption` and `purchase` transactions (reversals not subtracted) |
| `IncomeExpense` | `date_from, date_to, rollup_groups` → turnovers of income/expense + result | closing excluded entirely |
| `ByCounterparty` | `date_from, date_to, counterparty_id, kind_id` (0 = any) → `{counterparty_id, account_id, debit_value, credit_value}` | only postings with a counterparty; closing excluded |
| `NetWorth` | `as_of, at_market` → `assets, liabilities, net` | liabilities negative; `at_market`: qty × last price ≤ date (`as_of = 0` — any last); no price → book value + warning `NO_PRICE` (one per commodity) |

**Export** (`export.go`, `export.Source`). Transactions are read in batches by key `(date, id)` (`LIMIT 200`, then one postings query `WHERE txn_id IN …`); the cursor is closed before the next query (one connection), memory is one batch. Dictionaries are loaded fully; enum tables come through an injected `KindsReader` (`infra/sqlite` over the lookup repo). `Info` has the DB part only.
