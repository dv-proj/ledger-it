# Ledger It

[Русский](README.md) · [Guide by section](docs/guide.en.md) · [Technical description](docs/development.en.md)

**Ledger It** is a desktop application for personal finance and small household or business bookkeeping using double-entry accounting. It needs no server and no internet connection: all data is kept in a single file on your computer. The interface is available in English and Russian, with light and dark themes.

## What it is for

* Tracking money in accounts: cash, bank accounts and cards, deposits, loans, debts.
* Tracking income and expenses broken down by analytics: projects, cost centers, counterparties.
* Multiple currencies: exchange rates, currency exchange, converted balances.
* Goods and services: purchases, sales, transfers between locations, write-offs, stock balances by quantity and value. Cost by average or FIFO (lots, for example for securities).
* Contracts: work (salary), bank deposit, bank loan, vendor contract — with payment schedules and reminders.
* Period close: zeroing income and expenses and locking past periods against changes.

## Key concepts

* **Database** — a file with the `.ledgerit` extension. You can keep several databases (for example, personal and family) and switch between them.
* **Chart of accounts** — a tree of general ledger accounts. Each account has a code, a name, a kind (assets, liabilities, equity, income, expenses) and a currency. An account may have subaccounts; the balance is shown both for the account itself and together with its subaccounts.
* **Ledger operation** — a set of entries where total debit equals total credit. The application will not post an unbalanced operation.
* **Documents** — purchase, sale, account movement, currency exchange, inventory journal, contract operations. A document is entered in its natural form, and on **posting** the application builds the general ledger entries for it. A posted document is protected from changes; to correct it, unpost it first.
* **Draft** — a document or operation can be saved incomplete and finished later. Completeness and balance are checked only on posting.
* **Analytics** — additional attributes of entries (project, cost center, counterparty and your own). Analytic values form trees, and their combinations form sets that are selected in documents and lines.

## What the application contains

| Section | Contents |
|---|---|
| **File** | Open, create and close a database; settings: language, theme, WAL mode, database parameters |
| **References** | Currencies, exchange rates; items and services, units, storage locations (warehouses); salary accruals and deductions; analytic groups, values and combinations; enumerations |
| **Operations** | General ledger entries, currency exchange, account movement, item movements, purchases, sales, contracts, period closing |
| **Reports** | Item stocks, account activity, trial balance, income and expenses (charts), upcoming contract operations |
| **"GL accounts" tab** | Chart of accounts with balances — always open while a database is open |

Each section is described in detail in the [guide](docs/guide.en.md).

## Getting started

1. Start the application and click **"Create database"**.
2. Enter the name, the database language, the main currency, and the date and time formats. To see the application in action, check **"Test data"**: the database will receive a sample chart of accounts, three months of operations, currency exchanges and counterparties.
3. Choose where to save the file. The database opens on the "GL accounts" tab.
4. Enter operations from the **Operations** menu and see the result on the "GL accounts" tab and in the reports.

On the next start the last database opens automatically; up to ten recent databases are listed under **File → Open database**.

## Keyboard

All lists use the same keys:

| Key | Action |
|---|---|
| F2 | New |
| F7 or Enter | Open / edit |
| F6 | Duplicate |
| F8 | Delete |
| F9 | Post |
| Shift+F9 | Unpost |
| F5 | Refresh |

Windows can be moved by their title bar; window sizes, positions and column widths are remembered.

## For developers

Building, running, code structure, data storage and command-line mode are described in the [technical description](docs/development.en.md).
