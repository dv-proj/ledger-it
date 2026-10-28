# chart — chart of accounts

## Tree (nested sets, `shared/tree`)

Any hierarchical dictionary must use `shared/tree`; today only `accounts`.

- Columns `lft`, `rgt`, `depth` (0 = root); `parent_id` is only for validation — subtrees and rollups use `lft BETWEEN g.lft AND g.rgt`. Leaf: `rgt = lft + 1`.
- Numbering is shared by the whole forest: `lft`/`rgt` form `1..2N` without gaps or repeats; siblings ordered by `code` (binary compare).
- Operations (one DB transaction each): insert (shift right part +2), delete leaf only (−2), move subtree (moved to a negative area `lft' = −rgt, rgt' = −lft`, gap closed, gap opened under the new parent, moved back — hence the migration has `CHECK (lft < rgt)` only; positivity/continuity checked by `tree.Check`), code change (recompute `full_code` of the subtree, reorder among siblings).
- `full_code` = codes from root joined by `|` (stored, unique); `display_code` = `full_code` with `|` replaced by setting `account_separator`. API returns both; lookup accepts both forms.
- Invariants checked by `System.CheckIntegrity`: `parent.lft < child.lft < child.rgt < parent.rgt`, `child.depth = parent.depth + 1`, sibling order, `full_code`. `System.RebuildTree` recomputes everything from `parent_id` + code order.

## Account rules

- Parent is a group of the same `type`; no cycles; move into own subtree → `TREE_CONFLICT`; delete a node with children → `TREE_CONFLICT`; delete an account with postings or references (system codes, `default_expense_account_id`, snapshots) → `CONFLICT`.
- Duplicate code in a group (or duplicate `full_code`) → `INVALID_CODE`.
- Any account type may be in any commodity (system/default accounts are created in base). `inventory` needs `warehouse_id`; `receivable`/`payable` need `counterparty_id`. Non-group needs `commodity_id`.
- `Account.Update`: `purpose_kind` + `purpose_id` only together (`""`/0 clears); group type must equal the purpose kind's `item_type`; purpose taken by another group → `CONFLICT`; purpose on a leaf → `VALIDATION`. Type, role, commodity change only without postings; type change only if it matches the parent's type and there are no children. For auto-accounts the purpose fields are read-only (UI and domain).
- `Account.Close {id,date}` requires zero balance (`CONFLICT`); `Reopen` clears `closed_on`.
- `Account.List`: groups and closed accounts excluded unless `include_groups`/`include_closed`; ordered by `lft`.
- `Account.Tree.max_depth` — levels from the root level (1 = roots only), 0 = unlimited; nodes carry aggregated `value` and `qty` (+`qty_defined`: qty only when all leaves share one commodity).
- `Account.SetSystem {code, account_id}` rebinds a system code checking role/type.

## Purpose and auto-accounts

Purpose = `accounts.purpose_kind` (FK to `account_purpose_kinds`) + `purpose_id` (PK in `ref_table`, polymorphic, no FK; existence checked by app and `CheckIntegrity`). Unique pair; only on **groups**. Leaves are found by attributes: (`warehouse_id`, `commodity_id`) for inventory, (`role`, `counterparty_id`, `commodity_id`) for debts.

| purpose_kind | ref_table | parent system group | group code / name template | leaf role | leaf code / name template |
|---|---|---|---|---|---|
| `warehouse` | warehouses | `group_inventory` | `Склад_{code}` / `{name}` | inventory | `{commodity_code}` / `{commodity_name}` |
| `debtor` | counterparties | `group_receivable` | — (no group) | receivable | `Долги_{id}_{commodity_code}` / `{name} ({commodity_code})` |
| `creditor` | counterparties | `group_payable` | — (no group) | payable | same as debtor |

(Default templates are seeded by `System.Init` in the DB language.) Templates are changed by `Settings.SetAccountTemplates`; existing accounts are not touched.

**Templates (`CodeTemplate`: Parse, Validate, Render)**: `{id} {code} {name}` of the object; `{commodity_id} {commodity_code} {commodity_name}` in leaf templates only; `{{`/`}}` literal braces. Unknown placeholder, `|` or the separator in literal text → `VALIDATION` on save. After render `|` and the separator → `_`, trimmed, cut to 64; code collision in the group → suffix `_2`, `_3`, …

**Find-or-create (`AutoAccounts.InventoryAccount`, `DebtAccount`)**: 1) leaf by attributes anywhere in the tree; 2) else group by (purpose_kind, purpose_id); if none — create it from group templates under the parent system group (`is_auto=1`), or, without group templates, use the system group itself; 3) create the leaf (`is_auto=1`, `auto_code`/`auto_name` = rendered). So auto-accounts may be renamed/moved freely, and a user group with a purpose receives new leaves. Auto-accounts are also created inside `dry_run`/`save_draft` (they stay, empty).

**Regeneration**: `Update` of a warehouse/counterparty/commodity that changes `code` or `name` re-renders, in the same transaction, dependent `is_auto=1` accounts (groups by purpose, leaves by attribute) with current templates: `code` follows only while `code = auto_code` (then `full_code` of the subtree is recomputed), same for `name`/`auto_name`. Manual edits stop regeneration. The response lists `regenerated_accounts[]{account_id, old_full_code, new_full_code}` — including accounts whose `full_code` changed because their auto group was renamed.

## Default chart (`System.Init`, `create_default_chart=true`)

Created from Go (`app/commands/defaultchart.go`, texts `internal/datatext`) in the DB language: Russian codes with `RU_ru` (`АКТИВЫ|ДЕНЬГИ`), English with `EN_us`. English structure:

```
ASSET [group]: MONEY [group_money], DEPOSITS [group_deposits], INVENTORY [group_inventory], RECEIVABLE [group_receivable]
EQUITY: OPENING [opening_equity], RETAINED [retained_earnings]
EXPENSE [group_expense]: BAD_DEBT, CONSUMPTION|FOOD [consumption_default_expense], FEES, FX_LOSS, LOAN_INTEREST, REVAL_LOSS, SALE_LOSS, SHORTAGE, TAXES
INCOME [group_income]: FORGIVEN, FX_GAIN, INTEREST, OTHER, REVAL_GAIN, SALARY, SALE_GAIN, SURPLUS
LIAB: LOANS [group_loans], PAYABLE [group_payable]
```

Each leaf is bound to its system code. Without `create_default_chart` nothing is bound; `AutoAccounts` returns `NOT_FOUND` until groups are bound via `Account.SetSystem`. Money, deposit and loan accounts are created by the user. UI: groups without subgroups are collapsed on first show.

## Chart file (`ExportChart` / `ImportChart`)

Exchange model `chart.File` (`file.go`): JSON tree of accounts without ids, balances and tree columns (`format=ledger-it-chart`, `version=1`); commodity, warehouse, counterparty and purpose objects are given by code; system bindings by `system_code`. `File.Validate` checks the file against the DB-independent rules (format, enums, group/leaf shape, codes, sibling uniqueness, parent type, purpose pair, each known system code bound exactly once), `File.Nodes` walks it parent-first.

Import (`app/commands/chartfile.go`) runs only into a DB with an empty chart: resolves codes to ids (all missing codes at once), builds every account with `NewAccount` (+ `MatchesSystem`) before writing, then inserts parent-first through `AccountTree.Insert` (sibling order = code order), checks `ValidatePurpose` and binds system codes through `SystemAccounts.Bind`. Errors carry `details.field` = JSON path in the file. Full format and error list: `internal/api/jsonrpc/README.md` (ExportService).
