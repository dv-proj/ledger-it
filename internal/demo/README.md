# demo — test database

`demo.Build(ctx, clients)` builds the test DB through the generated JSON-RPC clients (the server is called in memory through its own `http.RoundTripper`, no port) and returns created ids. Entry points: `BuildFile`/`BuildFileAt(…, now)` (`ledgerd -demo -db <file>`, `task db:test`, menu «File → Create test database…»; old file and `-wal/-shm` removed, directory created), `BuildDB` (memory, used by `internal/testdb`).

- Language of the DB (`RU_ru`/`EN_us`) defines all data texts. **Every transaction, document, line, dictionary item and chart account has a description** in that language; `internal/e2e` checks there are no empty ones.
- Dates: the scenario runs in the calendar month before "today" (days 1/2/5/20/25/26 and the last day); period and rate for that month. Tests fix today = 2026-11-15 → October 2026 (`testdb.Today`), October closed, November open.

## Scenario (base RUB, scale 2)

Commodities `USD` (currency, 2), `COFFEE` (goods, `г`, 0), `MILK` (goods, `шт`, 0); both goods default expense = Food. Warehouse `HOME` (id 1). Counterparties in order: `EMPLOYER`, `SBER` (bank), `PYATEROCHKA` (shop), `IVAN` (person, id 4). Accounts: CARD (bank, RUB), CASH_USD (cash, USD), CAR loan (RUB, SBER). Auto-created: `Склад_HOME` group, its COFFEE and MILK leaves, `Долги_4_RUB`.

| # | Day | Operation | Data |
|---|---|---|---|
| 1 | 1 | OpeningBalance | CARD +5 000 000; CAR −50 000 000 |
| 2 | 1 | Salary | CARD 15 000 000, EMPLOYER |
| 3 | 2 | Exchange | CARD −950 000 → CASH_USD +10 000 |
| 4 | 5 | Purchase | CARD 150 000, PYATEROCHKA: COFFEE 1000 g / 120 000 (HOME); MILK 2 / 30 000 consume_immediately |
| 5 | 20 | Consume | COFFEE 250 g (HOME) |
| 6 | 25 | LoanPayment | CAR principal 2 000 000, interest 1 500 000 from CARD |
| 7 | 26 | DebtGive | IVAN from CARD 500 000 |
| 8 | last | Price.Set + RevalueAll | USD qty 100 → value 9 600 |
| 9 | — | Period.Create + Close | the whole month |

Extra (`extra.go`): one transaction of every remaining operation type (income, transfer, deposit_*, loan_receive, loan_interest_accrual, debt_collect/take/repay/write_off, stock_transfer, sale, inventory_adjustment, manual), an `adjustment` and a reversal — 29 transactions, all 25 types and 6 kinds; extra accounts CASH_RUB, DEPOSIT, LOAN2, warehouse DACHA. Non-base income/expense examples (USD): expense `SUBSCRIPTIONS_USD` (Purchase of a service, 500 USD from CASH_USD, qty = line amount), income `DEPOSIT_INTEREST_USD` and deposit `DEPOSIT_USD` (DepositInterest 250 USD, value 24 000, qty = −amount). The extra operations change the original expected balances of CARD, CAR, COFFEE, IVAN's debt and income/expense totals.

**Expected numbers are the source of truth in `internal/e2e/e2e_test.go`** (balances, IncomeExpense, Consumption, TrialBalance `SUM(closing_value) = 0`, CheckIntegrity clean, type/kind coverage).

## Tests on the demo DB (`internal/testdb`)

`testdb` builds the image once per process (`sqlite.Serialize`) and gives each test an independent in-memory copy: `testdb.DB(t, testdb.RU|EN)`, `testdb.Server(t, lang)` (clients + `*sql.DB`); in `server` tests `newDemoEnv(t)`. An empty memory DB (`newEnv`, `sqlite.OpenMemory(ctx, nil)`) only for init, migrations, triggers and errors on a clean state. Tests that expect English codes init with `Language: "EN_us"`. `server.Config.DB` accepts a ready DB (the caller closes it).

Export tests: results go to the in-memory `memsink`; the only test that touches the file system is the `infra/export/osfs` adapter (`t.TempDir()`).
