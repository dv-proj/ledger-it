# "Income and expenses" report: chart views

Sketches of all views: [sketches.html](sketches.html) (open in a browser; sample data, hover for tooltips; captions are
in Russian). Russian version: [README.ru.md](README.ru.md).

## Common

- Data comes from `IncomeExpenseService.GetIncomeExpense` (`api/income_expense.proto`): turnover of Income and Expenses
  accounts over the period, posted entries only, period-close operations excluded, split into periods (no split, day,
  week starting on Monday, month; at most 60 periods). For each account: its own entries (`own`) and with
  sub-accounts (`total`) in the account currency, and the same in the DB currency (`report_own`, `report_total`); income is credit minus debit, expenses are debit minus credit.
- Report parameters: period (by default from the day after the last period close, or from January 1, to today; empty
  dates are not accepted), view, split. Changing the view resets the split to that view's default.
- Charts are drawn by Apache ECharts through a thin wrapper (`frontend/src/charts`).
- No split by currency. An account's amount is shown in its currency, with the DB-currency amount in parentheses when
  they differ. Shares, percentages and chart totals are in the DB currency at the rate on the report end date (as
  `ResolveRate`); a missing rate is a violation naming the currency pair.
- A view designed for one side (income only or expenses only) is shown as a pair: income and expenses side by side.
- If a split is selected but the view does not use it (e.g. Sunburst), the output is repeated for each period; empty
  periods are skipped.
- Accounts with a negative total (more refunds than turnover) are left out of pie-like and area views and listed below
  the chart.

## Views

| Code | View | Default split | Status |
|---|---|---|---|
| `donut` | Donut chart | none | done |
| `bars` | Horizontal bars | none | done |
| `stacked` | Stacked columns | month | done |
| `versus` | Income vs expenses | month | done |
| `treemap` | Treemap | none | done |
| `sunburst` | Sunburst | none | done |
| `sankey` | Money flows | none | done |

### Donut chart (`donut`)

Shares of accounts of one level (as in GnuCash), total in the center. A pair: income and expenses. More than 6–7
slices is unreadable, so the tail folds into "Other". Familiar, shows the main item; close shares are hard to compare.
ECharts: `pie` with `radius: ['55%', '85%']`.

### Horizontal bars (`bars`)

The same data sorted by amount; account label on the left, amount right of the bar. A pair: income and expenses. More
precise than a pie, long names fit, no limit on rows. ECharts: `bar` with a category Y axis.

### Stacked columns (`stacked`)

X axis: split periods; a column is the period total, segments are top-level accounts (at most 5–6, the rest is
"Other"). Shows both volume and how the structure shifts over time (GnuCash "Expenses over time"). A pair: income and
expenses. ECharts: `bar` with `stack`.

### Income vs expenses (`versus`)

X axis: split periods; income bars go up from zero, expenses go down, a line shows the period balance (income minus
expenses) on the same scale. Answers whether income covers expenses; does not show the structure. One chart in the
DB currency. ECharts: two `bar` series (expenses negated) and a `line`.

### Treemap (`treemap`)

Account hierarchy: area is the amount, color is the top-level account, nested rectangles are sub-accounts; click drills
into an account. Fits the account tree naturally; small accounts get no labels. A pair: income and expenses. ECharts:
`treemap` with `leafDepth` and `breadcrumb` navigation.

### Sunburst (`sunburst`)

Multi-level ring: the inner ring holds second-level accounts (top-level accounts are virtual groups, just Income/Expenses,
so the ring would be one color), outer rings their sub-accounts. The center shows the
account kind and the total. Clicking a sector drills into it, clicking the center goes one level up. A node's value
uses positive parts only: the account's own entries (a separate "<account> (own)" sector when the account also has
shown sub-accounts) plus sub-accounts. Siblings below 1% of the chart total (at least two of them) fold into "Other".
Colors follow the order of top-level accounts; sub-accounts use shades of their ancestor's color. A pair: income and
expenses.

### Money flows (`sankey`)

Income sources → period budget → expense items and the remainder (savings; if expenses exceed income, a shortfall on the
left). Income and expenses in one picture. The middle node is notional: entries do not link a given income to a given
expense. Accounts are folded to level 1–2. One chart in the DB currency. ECharts: `sankey`.
