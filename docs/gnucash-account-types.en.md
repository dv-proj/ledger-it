# GnuCash account types and Ledger It account kinds

[Русский](gnucash-account-types.ru.md) · [Overview](../README.en.md) · [Guide by section](guide.en.md) · [Technical description](development.en.md)

## Contents

1. [What the application has](#what-the-application-has)
2. [Comparison with GnuCash](#comparison-with-gnucash)
3. [Summary](#summary)

## What the application has

### Account kinds

There are six account kinds:

| Code          | Kind               |
|---------------|--------------------|
| `assets`      | assets             |
| `liabilities` | liabilities        |
| `equity`      | equity             |
| `income`      | income             |
| `expenses`    | expenses           |
| `trading`     | trading accounts   |

### Account attributes

Attributes complement the kind:

- **account currency** (`currency_id`) — each account has one currency;
- **"money account"** (`money_account`) — inherited from the ancestor;
- **virtual account** (`is_virtual`) — not used in entries, serves as a group;
- **default analytics set** — filled into a new entry;
- **inverted balance sign** (`invert_sign`) — on for liabilities, equity and income.

### Tree rule

A child account must have the same kind as its parent.

## Comparison with GnuCash

| GnuCash type | Purpose in GnuCash | How the application covers it |
|---|---|---|
| **Bank** | Checking and savings accounts; can be reconciled against a statement and imported | Kind `assets` with the "money account" attribute. There is no separate "bank" type: a bank differs from cash only by its place in the account tree. No statement reconciliation or import |
| **Cash** | Wallet, cash desk | Same: `assets` with the "money account" attribute |
| **Credit Card** | Card debt. A liability that looks like a money account: purchases increase the debt | Kind `liabilities`. The "money account" attribute can technically be set on it. No card-specific logic (grace period, minimum payment). The closest is a `loan` contract, but it is designed for a loan with a payment schedule |
| **Asset** | Other assets: property, loans given, deposits | Kind `assets`. Deposits are kept as `deposit` contracts; goods and materials as entries with an item, warehouse and quantity on asset accounts |
| **Liability** | Loans, mortgage, other debts | Kind `liabilities` plus `loan` contracts: disbursement, payments, schedule, reminders |
| **Stock** and **Mutual Fund** | An account per security: tracked in units and money, quotes from the price database, unrealized gain | **Not covered.** Entries have a quantity, but only for items, i.e. goods in a warehouse. No security quotes and no mark-to-market revaluation. A security can be set up as an item, but there will be no market value or return |
| **Currency** (obsolete) | A foreign currency account treated as a "commodity" | Currency on every account, currencies reference, exchange rates reference, currency exchange |
| **Income** | Income sources | Kind `income` (inverted sign) and `work` contracts for salary |
| **Expense** | Expense categories | Kind `expenses`. Finer breakdown is done with analytics, not only with sub-accounts |
| **Equity** | Opening balances, retained earnings | Kind `equity`. The period-closing result account must be of this kind (this is checked). Opening balances are kept on an equity account; in the test data — `equity:opening` |
| **A/Receivable** | Customer debts: invoices, payments, debt aging | **Partially.** No separate kind; `assets` is used. There are sales documents; the customer is set by analytics. No customer contracts (contract kinds: `work`, `deposit`, `loan`, `vendor`), no aging report |
| **A/Payable** | Debts to vendors: bills, payments | **Partially.** Kind `liabilities` plus `vendor` contracts (delivery, payment, settlement account) and purchase documents. No aging report |
| **Trading** | Balance entries in different currencies and commodities, show the exchange result | Kind `trading`, works the same as in GnuCash: a top-level group and one account per currency. The application balances the difference in a two-currency document automatically |
| **Placeholder** flag (not a type) | Group account, entries to it are forbidden | The `is_virtual` attribute ("virtual account") |
| **Reverse balanced accounts** setting | Show liability and income balances with the opposite sign | `invert_sign` on the kind: display only, the DB stores the accounting sign |

## Summary

**Essentially the same:** five base classes (assets, liabilities, equity, income, expenses), trading accounts, group accounts, account currency, sign inversion.

**Done differently from GnuCash:** in GnuCash, subtypes are set by the account type (Bank, Cash, Credit Card, A/R, A/P). In the application the kind is only the base class; the rest comes from the "money account" attribute, contracts, documents and analytics. In particular, customer and vendor debts are kept with contracts and analytics, not with a separate account type.

**Not covered:**

- securities and funds (quotes, revaluation, return);
- separate credit card behavior;
- receivables as a full module (customer contracts, debt aging);
- bank statement reconciliation.
