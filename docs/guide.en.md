# Ledger It — guide by section

[Русский](guide.ru.md) · [Overview](../README.en.md) · [Technical description](development.en.md)

## Contents

1. [Main window](#main-window)
2. [Database and settings](#database-and-settings)
3. [Chart of accounts ("GL accounts" tab)](#chart-of-accounts-gl-accounts-tab)
4. [References](#references)
5. [Operations](#operations)
6. [Reports](#reports)
7. [General rules](#general-rules)

## Main window

* **Menu bar** — File, References, Operations, Reports, Help.
* **Toolbar** — buttons for the same commands as in the menu.
* **Tabs** — each document list and each report opens in a tab. Open tabs are remembered and restored the next time the same database is opened; report tabs are not restored.
* **Status bar** — information about the current database.

When no database is open, the "Open database" and "Create database" buttons are shown instead of tabs. The name of the open database is shown in the window title.

## Database and settings

### Creating a database

**File → Create database** opens a dialog:

* Database **name** and **database language** — the names of account kinds, operation types, units of measure and so on are created in this language; you can rename them later.
* **Default currency** — from the ISO 4217 list or your own: code, symbol, name and precision (how many minor units make one whole unit: 100 — cents, 1 — no fractional part).
* **Account code separator** — the character between account and subaccount codes in a full code (for example, `1.2.3`).
* **Date and time formats** and **decimal separator** — how dates, times and amounts are shown and entered. A hint and an example are shown under the fields.
* **Test data** — a sample to get acquainted: a chart of accounts with subaccounts and foreign-currency accounts, posted operations for the three previous months (salary, interest, loans, spending, currency operations), several drafts, currency exchanges and a list of counterparties.

Without test data, a standard chart of accounts is created: five virtual top-level accounts (assets, liabilities, equity, income, expenses), each with subaccounts for entries (cash, loans, period-close result accounts, other income, other expenses), and a group of currency trading accounts.

### Opening and closing

* **File → Open database → Choose…** — pick a `.ledgerit` file; the same submenu lists up to ten recent databases.
* **File → Close database**.
* On start the last database opens; if that fails, the reason is shown.
* A database created by a newer version of the application is not opened and not modified.

### Settings

* **Language** — English, Русский and any external translations found (see below); switches immediately and changes only the interface, database data stays as is.
* **Custom translation.** Copy `en_US.json` from the sources (`internal/i18n/locales`), translate the values and put the file named after the language, `xx_XX.json` (e.g. `de_DE.json`, case does not matter), into the `i18n` folder next to the executable or into the user settings folder (`~/.config/ledger-it/i18n` on Linux, `%AppData%\ledger-it\i18n` on Windows, `~/Library/Application Support/ledger-it/i18n` on macOS). Translations are read at startup; the language appears in the **Language** menu and in the database language lists. The `language.name` key sets the language name in the lists. Missing and empty keys are taken from English, unknown ones are ignored; a broken file is skipped with the reason in the log. A file named after a built-in language (`ru_RU.json`) replaces only the strings it contains. If the same file is in both folders, the user settings folder wins.
* A database language without a translation (the database was opened on another computer) is shown as is in the database parameters and saved unchanged; new names in such a database are created in English.
* **Theme** — System, Light or Dark.
* **Enable WAL** — SQLite journal mode: faster with frequent writes, but service files appear next to the database file.
* **Database parameters** — name, language, default currency, separators and formats of the open database; the creation date is read-only.

## Chart of accounts ("GL accounts" tab)

The tab is always open while a database is open and shows the tree of general ledger accounts.

How account kinds and attributes map to GnuCash account types is described in the [comparison with GnuCash](gnucash-account-types.en.md).

* **Columns**: code, name, currency, balance of the account itself and balance including subaccounts. Subaccounts can be collapsed.
* **Balance with subaccounts** is converted to the account currency at the latest rate. If a rate is missing, that currency's amount is left out of the total, and the application reports which rate is missing.
* **Balance sign**: liabilities, equity and income are shown with the opposite sign so that a normal balance is positive.
* **F2** — new account, **F7** — edit, **F8** — delete, **F5** — refresh.

Account fields:

* **Code** — the code segment within the parent; the full code is built from the codes of the ancestors. Accounts under one parent are always sorted by code.
* **Name**, **currency**, **parent** (on "Add" the account selected in the tree is prefilled; with no selection — top level) — an account can be moved, together with its subaccounts, to another branch of the same kind. A top-level account cannot be moved under another account, and a subaccount cannot be made a top-level account.
* **Virtual** — the flag of a group account: it cannot be chosen in entries, contracts or locations — use its subaccounts. On a top-level account the flag is set automatically and cannot be cleared; on other accounts it can be set and cleared (set only if the account has no operations). The flag of a trading account cannot be changed.
* **Kind** — set on a top-level account; subaccounts inherit it.
* **Money account** — cash, bank account, card; can be inherited from the parent. Income to an account from a money account is not allowed in the "Account movement" document: a transfer between your own money accounts is entered as an expense of the sending account.
* **Default analytics** — an analytic set that is filled into a new document line when the account is chosen, and that defines the allowed analytic values (see [Analytic groups](#analytic-groups-values-and-combinations)).

Restrictions: the currency cannot be changed if the account has entries; an account with subaccounts or entries cannot be deleted. Currency **trading accounts** are created automatically with the currency: they balance operations in two currencies. Only the name of a trading account can be changed.

## References

### Currencies

The list of currencies in the database. A new currency is easy to pick from the standard ISO 4217 list. The symbol and name can always be changed; the code and precision only while the currency is not used anywhere. Deleting a currency also deletes its trading account; the default currency and a currency that has entries or rates cannot be deleted.

### Exchange rates

A list of rates with filters by date and currency. A rate is entered as a pair of amounts: "100 USD = 9,000 RUB". The pair is stored in reduced form; there is one rate per date and pair. Rates are also added automatically: when an operation in two currencies is posted, the rate is taken from its amounts.

### Items and services

A two-part window: the group tree on the left, the items of the selected group on the right ("with subgroups" checkbox, search by name and SKU).

* An **item group** defines the accounts used by documents: **expense account** (services and goods "expensed on purchase"), **income account** (sales) and **cost of sales account**, as well as the default **"expensed on purchase"** flag. An empty value is inherited from the parent group. A group account may be a summary account: then its subaccount in the required currency is picked for the document.
* **Valuation method** of the group — **average** or **FIFO** (default: average); an empty value is inherited from the parent group. FIFO tracks cost by lots (see "FIFO lots"). The method cannot be changed if that changes the valuation of an item that has stock or posted lines; the same applies to moving a group and changing an item's group.
* **Item**: name (unique within the group), SKU (unique), type — **goods** or **service**, unit of measure. Stock is tracked for goods only.

An item that has stock or operations cannot be deleted, and its unit cannot be changed.

### Units

Code, name and precision (how many fractions make one unit: 1 — pieces, 1000 — grams in a kilogram). A new database has pcs, kg, l, hour. The code and precision of a unit in use cannot be changed.

### Storage locations (Warehouses)

Code, name and **location account** — the general ledger account that carries the value of the stock; its currency is the stock currency of the location. The account cannot be changed while the location has stock. A new database has the "Main" location.

### Item lots

All FIFO lots (see "FIFO lots") in queue order: by lot date (equal to the source batch date), then number. Columns: lot number and date, item, type, number, date and notes of the general ledger batch that created the lot, the posted flag and the lot's current remaining stock across all warehouses (quantity and amount). Filters: item and operation types (several). The **"GL entries"** button (or a double click, **Enter** on a row) opens a window with the lot's general ledger entries — the receipt, outflows, transfers and revaluations; a double click or **Enter** on an entry opens its batch in the "GL entries" tab. The **"Source batch"** button opens the batch that created the lot. The **"Create lot"** button opens a window to choose an unposted general ledger batch and an item valued by FIFO: only the lot is created (dated with the batch), the batch lines are not changed. The **"Delete lot"** button (after a confirmation) deletes the selected lot of an unposted batch if no line refers to it; otherwise the reason is shown. The data is re-read every time you switch to the tab; **F5** refreshes it.

### Salary accruals and deductions

Kinds of payout lines for work contracts: name, **direction** (accrual — income, or deduction — expense, tax), default account and analytic set. Editing this reference does not change payouts already entered.

### Analytic groups, values and combinations

Analytics are additional dimensions of accounting.

* **Analytic groups** — the dimensions themselves. A new database has "Project", "Cost center" and "Counterparty". The order of groups is their display priority. The **"Check hierarchy"** flag turns on a check: the value in a document must equal the value in the account's default analytics or lie below it in the tree.
* **Analytic values** — the tree of values of each group (for example, counterparties "Partners → Landlord").
* **Analytic combinations** — sets of values, at most one per group. It is a set that is selected in documents and lines (the "Analytics" field); an identical set is never duplicated.

A value or group used in documents cannot be deleted.

**How analytics reach the entries.** The base is the account's default analytics; on top of it comes the document header analytics, then the line analytics: a set value replaces the previous one, an empty value changes nothing.

### Enumerations

Short system lists: account kinds, operation types, inventory operation types, item types, cost methods, contract kinds and states, contract operations, loan repayment kinds. Entries cannot be added or deleted, but they can be renamed and reordered.

## Operations

All documents work the same way: a list in a tab with filters (period, posted flag, document number and others), a document window, draft → posting → unposting if needed. Errors are shown next to the fields that need fixing; if there is any error, nothing is saved or posted. The filter of the GL entries tab is saved in the database and restored on the next start. A date typed into a list filter applies at once only when it is complete in the database format; shortened input (for example a single number, a day of the current month) applies on Enter or when you leave the field.

The GL entries, Purchases, Sales, Inventory journal and Contracts lists are split horizontally. The top part holds the filters, all the buttons and the document headers; the bottom part shows the lines of the selected document (for contracts, its operations with their own buttons). Drag the border between the parts with the mouse, or move it with the Up and Down arrows when it has focus; its position is remembered separately for each list. Double-clicking a line in the bottom part, or pressing **Enter**, opens the document.

### General ledger entries

Manual operations: date and time, notes and lines (account, debit or credit amount, analytics, and for goods — location, item and quantity).

* A draft can be saved in any state; empty lines are dropped.
* **Posting (F9)**: in each currency debit equals credit, at most two currencies, at least two lines. With two currencies the rate is derived from the amounts and saved to exchange rates; the currency difference is closed by trading-account lines entered manually.
* A line with goods changes the item's stock at the location; you cannot write off more than is in stock.
* **Lot** (the "Lot" column): for a FIFO item the user chooses the line's lot — the field is enabled only for such items. The list shows the lots of the line's item, newest first: lot number and date, remaining stock at the line's location (quantity and amount; not shown while the line has no location), source batch (type, number, date, notes); the **"..."** button opens the item's lots window, a double click or **Enter** picks a lot. In that window the **"Create lot"** button creates a lot of the current batch for the line's item and picks it right away; it is disabled until the batch is saved (the batch is never saved automatically). Changing or clearing the item clears the lot. A line is never split by lots: an expense from several lots is several lines, a line with zero quantity revalues the chosen lot. Saving stores the lines exactly as entered (the lot must exist and belong to the line's item). A receipt of a manual operation is posted into a lot of its own batch (created with the "Create lot" button or the checkbox below) or into a lot of another posted batch dated no later than the receipt; a lot nobody used is not a violation. The **"Create lots automatically on save"** checkbox in the batch window (off by default, stored nowhere) makes saving create a new lot of this batch for every receipt line of a FIFO item with a location and an account and without a lot (one lot per line) and put it into the line; without the checkbox saving changes no line. The column is shown in the batch window and in the entries list.
* **Posting never changes the lines.** A FIFO line (expense, revaluation, receipt) without a lot and a line with a lot of a non-FIFO item are not posted; a lot of another batch must be posted and dated no later than the batch (a lot of the batch itself always fits; a lot's date is the date of its source batch, so it moves with the date of a draft); the lot's stock at the location (all lines of that lot and location together) must suffice, and a lot cannot keep an amount without quantity. Violations are shown at the line's lot field.
* A posted operation cannot be changed or deleted — unpost it first (**Shift+F9**).
* Operations created by documents (exchange, purchase, period close and so on) can only be viewed here: they are changed through the document itself.

List filters: period, account, analytics, posted flag.

### Currency exchange

Buying or selling currency between two of your accounts in different currencies: source account and amount, target account and amount, analytics, notes. Posting creates an operation with four entries: credit of the source account, debit of the target account, and two entries on the currency trading accounts; the rate is saved. Unposting deletes that operation.

### Account movement

A document for one account (cash, card, bank account): the header holds the account, the lines hold the offset account, amount (income "+" or expense "−"), analytics and a note. Totals of income, expense and balance are shown at the bottom. All accounts are in the header account's currency. Posting creates a pair of entries per line.

Convenient for bank statements and everyday spending. A transfer between your own money accounts is entered as an expense in the document of the sending account.

### Item movements

An inventory journal of four kinds; the kind is chosen when the journal is created:

* **Item receipt** — goods coming into a location; the header holds the location and the offset account the value comes from (for example, equity when entering opening balances).
* **Item writeoff** — goods leaving a location to an offset account (for example, to expenses). You cannot write off more than is in stock.
* **Item transfer** — from one location to another (including one with a different currency).
* **Stock correction** — surpluses (positive quantity and amount) and shortages (negative) at one location; surpluses and shortages have their own offset accounts.

A line holds the item (goods only), quantity, amount and analytics. If the location currency differs from the offset account currency, the document amount in the second currency is entered: it is distributed over the lines proportionally, and the currency difference is closed by trading entries.

### FIFO lots

For an item with the **FIFO** valuation method, each document receipt (purchase, inventory journal receipt, correction surplus, vendor contract delivery) creates a lot dated with the document date. A document sets the lots itself when posting creates the lines of its general ledger batch: a receipt gets a new lot, an expense or revaluation gets lots from the current stock (the line is split into parts by lots). Users never enter lots in documents. Posting does not change the batch lines — it only checks them and updates stock; unposting also reverts stock only. In manual operations the user chooses the lot (see "General ledger entries"): creates it explicitly (the "Item lots" tab, the lot pick window) or with the auto-create checkbox on save; copying a batch (F6) copies the line lots as they are.

* A document **expense** (sale, write-off, shortage, transfer) takes lots in order of lot date, then number. The cost of a part of a lot is proportional to the quantity; if a lot is used up, its whole amount is written off. The system calculates the expense amount: the amount entered in the document is not used for FIFO.
* **Revaluation** (a correction line with zero quantity) is spread over lots in proportion to quantity; the rounding remainder goes to the latest lot.
* **Transfer** moves the lot with its date to the destination location; no new lot is created. A transfer of FIFO items between locations with accounts in different currencies is forbidden.
* **Chronology**: an expense or revaluation cannot be dated earlier than the last movement of the item at the location. A receipt may be backdated, but not earlier than the last expense or revaluation.
* **Unposting**: a receipt cannot be unposted if its lot has already been used. Unposting an expense is always allowed and returns quantity and amount to the lots. Unposting a transfer or revaluation is forbidden if later expenses or revaluations used the affected lots at that location.

### Purchases

Receipt of goods and services from a vendor.

* **Header**: date, vendor (analytics), settlement account (cash, card, vendor account), location.
* **Lines**: item, quantity, amount, **"expensed on purchase"** flag (by default from the item group), line analytics.
* **Posting**: the settlement account is credited with the document total; goods are debited to the location account and increase stock; services and goods "expensed on purchase" go to the item group's expense account. A goods line of a FIFO item creates a lot dated with the document date ("FIFO lots").
* If the location currency differs from the settlement currency, the amount in the location currency is entered, and the cost is distributed over the lines proportionally.

### Sales

Shipment of goods and services to a customer.

* **Header**: date, customer (analytics), settlement account, location. **Lines**: item, quantity, revenue.
* **Posting**: the settlement account is debited with the document total, the group's income account is credited with the revenue; goods are written off the location to the group's cost of sales account at the **average cost** of the stock at posting time (for a FIFO item — from lots in FIFO order, see "FIFO lots"). Line cost is shown after posting.
* You cannot sell more than is in stock.

### Contracts

A tab with the list of contracts and the operations of the selected contract. A contract has a kind, currency, validity dates, analytics (usually the counterparty), notes and a state: **draft → open → closed**. The state is changed by the posted **Open** and **Close** operations; after opening, the terms change only through an **Amend** operation, and unposting it restores the previous terms. All operations are saved as drafts first and then posted; their date must be within the contract term.

Contract kinds:

* **Work** — net salary (for information) and income account. The **Payout** operation holds the receiving account and lines of accruals and deductions from "Salary accruals and deductions"; the total of the lines is the net amount.
* **Bank deposit** — rate, capitalization, deposit, interest income and payout accounts. Operations: **top-up**, **partial withdrawal**, **interest** (to the deposit account with capitalization, otherwise to the payout account), **other payment** (fees, penalties). The list shows the deposit balance.
* **Bank loan** — amount (or limit for a **revolving line**: credit card, overdraft), rate, number of payments, repayment kind (**equal principal** or **annuity**), loan, interest and payment accounts. Operations: **drawdown**, **payment** (principal + interest), **other payment**. **Payment calculation** builds a schedule from the last payment and can create payment drafts right away. A loan with outstanding debt cannot be closed.
* **Vendor contract** — balance (settlement) account, costs account, location and a delivery line template. Operations: **delivery** (goods to stock, services and goods "expensed on purchase" to costs, paid immediately or on credit), **payment** to the vendor, **refund** from the vendor, **other payment**. A new payment suggests the debt amount by default, a refund — the advance amount. The balance account can be changed, also for an open contract, while the contract has no posted operations (the opening does not count); unposted payments and refunds move to the new account.

**Reminders.** A contract has periodicity rules for its operations: every N days, or by day of week, month, quarter, half-year or year, plus how many days in advance to notify. From the rules you can create operation drafts in bulk for a period or for N dates (copies of a chosen sample). For a loan, the rule of the "Payment" operation sets the payment schedule and, after opening, changes only through an amendment.

### Period closing

Closing as of a date (by default — the end of the previous month):

* Balances of all income and expense accounts at the end of the day are zeroed by entries broken down by account and analytics. The result goes to the **income and expense summary accounts** — equity accounts chosen once and remembered (it can be one account). A subaccount with the currency code is created under them for each currency.
* **Preview** shows the future entries, totals per currency (income, expenses, result) and warns about unposted documents in the period.
* After closing, operations and documents dated on or before the close date cannot be posted or unposted.
* Only the last closing can be reopened; the lock then returns to the previous closing.
* The **TB** button builds the trial balance for the period of the selected closing: from the day after the previous closing to the selected closing date (no start for the first closing).

### Recounting balances

Operations menu → **"Recount account balances…"** and **"Recount item stocks…"** — check and repair of the stored balances. Account and item balances are maintained automatically on posting; a recount is for verification and for recovery after a failure or manual changes to the database.

* The window selects the sections — **Account balances**, **Item stocks** or both — and a mode: **Check only** (nothing is written, discrepancies are shown) or **Check and fix** (after confirmation, discrepancies are overwritten with the recomputed values).
* Posted operations and entries are never changed. The result shows how many were checked and how many discrepancies were found (or fixed), with the was/became values for each. Amounts and quantities are in minimal units.

## Reports

The parameters of each report are saved in the database and restored the next time it is opened.

A report can be opened several times: each open is a new tab with its own parameters, and the tab title gets the open number, e.g. "Trial balance (3)". The numbers are shared by all reports and run from the application start.

### Item stocks

Quantity and value of goods by location: item, SKU, type, group, location, location account, currency, quantity, amount. Filters: location, location account, item group (with subgroups), currency, search by name or SKU, "Hide zero balances". The "By lots" option shows one row per FIFO lot with the columns "Lot date" and "Document" (the source document of the lot or the ledger operation). **F5** — refresh.

### Account activity

Entries of an account for a period: date, operation, offset, analytics, location, item and quantity, debit or credit amount and the **balance after each entry**. Totals per currency are shown at the bottom: opening balance, debit and credit turnover, closing balance.

Parameters: account, period (empty bounds — the whole period), "Exclude subaccounts", posted flag (all, posted, unposted). The report can be **printed** and **saved as HTML**.

### Trial balance

For every account of the tree and each of its currencies: opening balance, debit and credit turnover for the period, closing balance. Balances are split into "Dr" and "Cr" columns. An account row includes the entries of all its subaccounts; tree nodes can be collapsed and expanded. Totals per currency are shown at the bottom.

Parameters: period (empty bounds — the whole period), account (empty — all accounts; otherwise the account with its subaccounts), posted flag, "By analytics" — rows per analytic set of the account's own entries under the account, "Show zero rows", "Only with turnover" — hides accounts without turnover for the period (totals stay complete), level — the deepest tree level to show. Double-click or **Enter** on an account row opens "Account activity" for the same period. The report can be **printed** and **saved as HTML**.

### Income and expenses

Charts of income and expense account turnover for the period: posted entries only, period-close operations excluded. An account's amount is shown in its own currency and, if that differs from the database currency, the database-currency amount follows in parentheses. Chart shares are computed in the database currency at the rate on the report end date (the latest rate not after it, otherwise a cross rate via the database currency); if a rate is missing, the report names the currency pair. Income and expenses are shown side by side, with no split by currency.

Parameters: period (by default from the day after the last period close, or from January 1, to today; empty dates are not accepted), view, split (none, by day, by week starting on Monday, by month; at most 60 periods). Changing the view resets the split to that view's default. A view that does not show time is repeated for each period when a split is selected; empty periods are skipped.

Views (all start from second-level accounts, the children of the Income and Expenses accounts):

* **Donut chart**: account shares with the total in the center; at most 7 slices, the tail is gathered into "Other".
* **Horizontal bars**: accounts sorted by amount, the amount right of the bar.
* **Stacked columns**: split periods on the axis, segments are the five largest accounts and "Other".
* **Income vs expenses**: one chart, income bars up, expenses down, a line for the period balance.
* **Treemap**: rectangle area is the account amount, subaccounts nested inside; click drills into an account.
* **Sunburst**: the inner ring holds second-level accounts, outer rings their subaccounts, the total is in the center; clicking a sector drills into the account, clicking the center goes one level up.
* **Money flows**: income sources → budget → expense items and the remainder (or a shortfall on the left); one chart per period.

Small accounts (below 1%) are gathered into "Other", accounts with a negative total (more refunds than turnover) are listed below the chart.

### Upcoming contract operations

For open contracts with reminder rules — the nearest outstanding planned operation: date, contract kind, operation, analytics, notes. Overdue dates are highlighted. The "Only within the notify range" flag keeps the contracts that are due for a reminder. A posted operation resets the count: the nearest date is the first scheduled date after the latest operation of that kind, and dates missed before it are not shown. An operation posted before a scheduled date does not close that date. Drafts do not count.

## General rules

* **Picking from a reference** — a field with a filter and a "..." button that opens the reference window for selection (double-click or Enter on a row).
* **Checks** are done by the application on saving and posting; all errors found are shown at once next to the corresponding fields.
* **Data protection**: a posted document or operation cannot be changed or deleted — unpost it first. A reference item used in documents cannot be deleted.
* **Currencies in a document**: at most two currencies; the difference between them is closed automatically by trading-account entries, and the rate is saved to exchange rates.
* **Time** of operations is entered in local time and stored in UTC.
