# operations — business-operation builders

Each operation is a pure function `Xxx(env operations.Env, in XxxInput) (ledger.Draft, error)`. `Env` = base currency + system-account lookup; `Header` = `OpBase` fields; accounts come as `operations.Account` (attributes loaded by the scenario). The scenario `app/commands.Operations.post`: `RequireInit` → idempotency replay → builder → `PostingService.Post`. Empty `Draft.Lines` → response without a transaction (+ a warning). Every operation supports `dry_run`, `idempotency_key`, `save_draft`, `draft_id` (`ledger/README.md`).

Notation: `M` money account, `B` base currency, `[sys]` system account; `cost` = average cost, `carry` = carry value, `est` = explicit value or market.

| Method | Postings (account: qty / value) | Remainder |
|---|---|---|
| OpeningBalance | account: qty / value (unset: B → qty, else market); `[opening_equity]`: −value | — |
| Salary | `to`: +amount / est; `[tax_expense]`: +tax; income: −(value+tax) (income in the currency of `to`: qty −amount) | — |
| Income | `to`: +amount / est; income: −value | — |
| Transfer | `from`: −(amount+fee) / cost; `to`: +amount / carry; fee: rest of value | — |
| Exchange | `from`: −from_amount / cost; `to`: +to_amount (B → to_amount, else carry); fee from `from` | `fx_gain`/`fx_loss` |
| DebtGive | receivable(cp): +amount / carry; M: −amount / cost | — |
| DebtCollect | M: +amount / est; receivable: −amount / cost | fx |
| DebtTake | M: +amount / est; payable: −amount / carry | — |
| DebtRepay | payable: +amount / cost; M: −amount / cost | fx |
| DebtWriteOff | receivable: −amount ↔ `[bad_debt_expense]`; payable: +amount ↔ `[debt_forgiven_income]` | — |
| DepositPut | deposit: +amount / carry; M: −amount / cost | — |
| DepositWithdraw | M: +amount / market; deposit: −amount / cost | fx |
| DepositInterest | `to` (0 = deposit itself): +amount / est; `[interest_income]`: −value | — |
| LoanReceive | `to`: +amount / market; loan: −amount / carry; fee: `to` −fee, `[bank_fee_expense]` +fee | — |
| LoanPayment | loan: +principal / cost; `[loan_interest_expense]`: +interest; `[bank_fee_expense]`: +fee; `from`: −(principal+interest+fee) / cost | fx |
| LoanAccrueInterest | `[loan_interest_expense]`: +market; loan: −amount / market | — |
| Purchase | below | allocation |
| Consume | inventory: −qty / cost; expense: +value | — |
| StockTransfer | inv(from_wh): −qty / cost; inv(to_wh): +qty / carry | — |
| Sale | `to`: +(amount−fee) / est; `[bank_fee_expense]`: +fee; asset: −qty / cost | `asset_sale_gain`/`_loss` |
| InventoryAdjust | shortage: inv −Δ / cost, `[inventory_shortage]` +value; surplus: inv +Δ / value, `[inventory_surplus]` −value | — |
| Revalue / RevalueAll | account: qty 0 / Δ | see below |

## Rules by group

**Money and roles.** Money accounts: `cash/bank` (+ `deposit/investment` for Transfer/Exchange/Income/DepositInterest); deposit `deposit/investment`; loan `loan`. Any pair of accounts with different commodities → `COMMODITY_MISMATCH` (Exchange requires different ones); `details.field` always set. Defaults for 0 ids: income `salary_income`/`interest_income`, tax `tax_expense`, fee `bank_fee_expense`, interest `loan_interest_expense`, write-off `bad_debt_expense`/`debt_forgiven_income`.

**Foreign-currency debits.** Transfer with fee and Exchange/LoanPayment from a non-base account write each part (transfer, fee, interest) as its own line so each gets its share of average cost; the expense line carries its line's value. In base currency Transfer and LoanPayment write one line `−(amount+fee)` / `−(principal+interest+fee)`. Difference between credited value and written-off cost (Exchange, LoanPayment principal, Debt*, DepositWithdraw) → `fx_gain`/`fx_loss`.

**Income, expense and equity accounts in a non-base commodity.** Such a line gets its qty only from an amount in the same commodity: carry lines take it from their source (engine: Income, DepositInterest, DebtWriteOff, OpeningBalance through `opening_equity`, LoanAccrueInterest), Purchase service line paid in non-base currency `X` with an expense account in `X` → `qty = amount`, Sale fee in the currency of `to` (explicit `fee_account_id`) → `qty = fee`, Salary income account in the currency of `to` → `qty = −amount` (value includes tax). Amounts in base currency (fees/interest/tax paid from base, Salary tax, revaluation and balancing results) are written as `value`-only lines, so a non-base account there → `COMMODITY_MISMATCH` (`NON_BASE_QTY_REQUIRED`); same for a commodity different from the received/paid one (goods → expense in Consume, consume_immediately, shortage; USD income for a EUR receipt). Default system accounts are base; a foreign one is chosen explicitly. Income in kind: Income to an `investment` account in that commodity, or a manual transaction for inventory.

**Valuation sources.** DepositWithdraw — market (`NO_PRICE`); DebtCollect/DebtTake — explicit `value` or market; LoanReceive/LoanAccrueInterest — market (no value field). Salary in foreign currency: the scenario computes value (explicit or market) so the income line is one `−(value+tax)`.

**Debts.** The engine does not control balances of base-currency accounts, so DebtCollect/DebtRepay/DebtWriteOff/LoanPayment(principal) check `amount ≤ debt` themselves (`INSUFFICIENT_QTY`); in foreign currency the engine does. `debt_account_id = 0` → find/create by (role, counterparty, commodity). DebtWriteOff without `op.counterparty_id` takes the debt account's counterparty.

**Purchase.** `SUM(lines.amount) = pay_amount`; `pay_account` roles `cash`, `bank`, `loan`. Goods line: `commodity_id` or `target_account_id` (roles `inventory`/`investment`/`other_asset`), `qty > 0`, warehouse or target; service line: `expense_account_id` required. The scenario computes `|value|` of the payment in advance (B → `pay_amount`; foreign asset → `ledger.AverageCost`; foreign liability growth → market, payment line gets explicit value) and allocates it by `shared.Allocate` (weight = `amount`). Goods → `inventory(wh, commodity)` `+qty / value_i` (account auto-created); service → expense `+value_i`. `consume_immediately`: `inventory +qty / value_i`, `inventory −qty` (engine: average incl. this receipt) and expense with carry; empty stock → exactly `value_i`, otherwise a mix by average. Expense account: line → `commodity.default_expense_account_id` → `consumption_default_expense`.

**Consume / StockTransfer.** Line = explicit inventory account or warehouse + commodity. `all` — balance on the date minus what this operation already wrote off; zero balance or missing source → `INSUFFICIENT_QTY`. Receiver of a transfer is auto-created; Consume/Sale only look the stock account up.

**Sale.** Revenue in foreign currency valued by `received_value` (for the whole `amount`) or market, split between receipt and fee proportionally to `amount−fee` and `fee`; `received_value` ignored for B. `fee_amount < amount`.

**InventoryAdjust.** Δ = `actual_qty` − balance on the date. Surplus value: `surplus_value` → market → average → `NO_PRICE`. Kind `regular`, type `inventory_adjustment`. Δ = 0 → no transaction, warning `NOTHING_TO_ADJUST`.

**Revaluation.** No engine balancing: per account a line `qty 0 / Δ` (`Δ = new_value − V`; `new_value` explicit or `round(Q × price)` by last price ≤ date; balance on the operation date) plus result lines in B grouped by account: `fx_gain`/`fx_loss` for `currency`, `revaluation_gain`/`_loss` for `goods/property/security/other`; chosen by the sign of Δ (Δ > 0 → income line `−Σ`), so liabilities in currency need no special rule; up to four result lines. Only non-base asset/liability accounts (else `VALIDATION`). `Revalue` with Δ = 0, or `RevalueAll` with no lines → no transaction, warning `NOTHING_TO_REVALUE`; `Revalue` without price and `new_value` → `NO_PRICE`. `RevalueAll` selects open leaves of `asset`/`liability` not in B, `roles` empty = all, `commodity_kinds` empty = `["currency"]`, `qty ≠ 0` on the date; accounts without a price → warning `NO_PRICE:<account_id>`. A repeated `RevalueAll` at the same price creates nothing.
