import type {AccountRef, Currency} from '@/api/gen/common'
import type {Contract, ContractTerms, ContractTermsInput, ContractVendorLineInput, ContractVendorTemplateLine} from '@/api/gen/contract'
import {lineAccountText} from '@/batches/rows'
import {minorText, refId} from '@/docform/fields'
import {formatMoney, parseScaled} from '@/format/scaled'
import {apiDateText, dateTextToApi} from './dates'
import {rateText, rateValue} from './rate'

// Условия договора, меняемые операцией «Изменение условий»: дата окончания (у всех видов) и условия своего вида
export type TermKey =
  | 'date_end' | 'rate' | 'capitalization' | 'interest_account' | 'payout_account' | 'salary' | 'income_account'
  | 'amount' | 'payments_count' | 'repayment_kind' | 'payment_account' | 'period_kind' | 'day_no'
  | 'expense_account' | 'location' | 'template'

export const DEPOSIT_KIND = 'deposit'
export const WORK_KIND = 'work'
export const LOAN_KIND = 'loan'
export const VENDOR_KIND = 'vendor'
// Операция кредита, правило напоминаний которой задает периодичность платежей (условие кредита)
export const LOAN_PAYMENT_RULE = 'payment'

const KIND_TERMS: Record<string, readonly TermKey[]> = {
  [DEPOSIT_KIND]: ['rate', 'capitalization', 'interest_account', 'payout_account'],
  [WORK_KIND]: ['salary', 'income_account'],
  [LOAN_KIND]: ['rate', 'amount', 'payments_count', 'repayment_kind', 'interest_account', 'payment_account', 'period_kind', 'day_no'],
  [VENDOR_KIND]: ['expense_account', 'location', 'template'],
}

/** Условия вида договора в порядке показа: дата окончания и условия вида. */
export const termKeys = (kind: string): TermKey[] => ['date_end', ...(KIND_TERMS[kind] ?? [])]

// Ключ перевода подписи условия
const LABELS: Record<string, Partial<Record<TermKey, string>>> = {
  '': {
    date_end: 'contract.field.date_end', salary: 'contract.work.field.salary', income_account: 'contract.work.field.income_account',
    amount: 'contract.loan.field.amount', payments_count: 'contract.loan.field.payments_count', repayment_kind: 'contract.loan.field.repayment_kind',
    payment_account: 'contract.loan.field.payment_account', period_kind: 'contract.loan.field.payment_period', day_no: 'contract.loan.field.payment_day',
    expense_account: 'contract.vendor.field.expense_account', location: 'contract.vendor.field.location', template: 'contract.vendor.field.template',
  },
  [DEPOSIT_KIND]: {
    rate: 'contract.deposit.field.rate', capitalization: 'contract.deposit.field.capitalization', interest_account: 'contract.deposit.field.interest_account',
    payout_account: 'contract.deposit.field.payout_account',
  },
  [LOAN_KIND]: {rate: 'contract.loan.field.rate', interest_account: 'contract.loan.field.interest_account'},
}
// revolving - договор - возобновляемая кредитная линия: сумма кредита у нее - лимит задолженности
export const termLabelKey = (kind: string, key: TermKey, revolving = false): string =>
  revolving && key === 'amount' ? 'contract.loan.field.limit' : LABELS[kind]?.[key] ?? LABELS['']![key] ?? key

// Поле нарушения изменения условий (backend) -> условие формы
export const AMEND_FIELD_MAP: Record<string, TermKey> = {
  date_end: 'date_end',
  'deposit.rate': 'rate', 'deposit.capitalization': 'capitalization', 'deposit.interest_account_id': 'interest_account', 'deposit.payout_account_id': 'payout_account',
  'work.salary': 'salary', 'work.income_account_id': 'income_account',
  'loan.rate': 'rate', 'loan.amount': 'amount', 'loan.payments_count': 'payments_count', 'loan.repayment_kind_id': 'repayment_kind',
  'loan.interest_account_id': 'interest_account', 'loan.payment_account_id': 'payment_account', 'loan.payment_period_kind': 'period_kind', 'loan.payment_day_no': 'day_no',
  'vendor.expense_account_id': 'expense_account', 'vendor.location_id': 'location', 'vendor.template': 'template',
}

/** Текущие условия договора; периодичность платежей кредита - его правило напоминаний для «Платежа». */
export function contractTerms(c: Contract): ContractTerms {
  const rule = c.remind_rules.find((r) => r.operation_id === LOAN_PAYMENT_RULE)
  const d = c.deposit
  const l = c.loan
  return {
    date_end: c.date_end,
    deposit: d ? {rate: d.rate, capitalization: d.capitalization, interest_account: d.interest_account, payout_account: d.payout_account} : undefined,
    work: c.work,
    loan: l ? {
      rate: l.rate, amount: l.amount, payments_count: l.payments_count, repayment_kind_id: l.repayment_kind_id, interest_account: l.interest_account,
      payment_account: l.payment_account, payment_period_kind: rule?.period_kind ?? '', payment_day_no: rule?.day_no ?? '0',
    } : undefined,
    vendor: c.vendor ? {expense_account: c.vendor.expense_account, location: c.vendor.location, template: c.vendor.template} : undefined,
  }
}

// Строки шаблона для сравнения: ТМЦ, количество, сумма и признак расхода по порядку
type VendorLineLike = {item_id: string; qty: string; amount: string; expensed: boolean}
const templateKey = (lines: readonly VendorLineLike[]): string => lines.map((l) => [l.item_id, num(l.qty), num(l.amount), l.expensed].join(':')).join('|')
const templateLines = (lines: readonly ContractVendorTemplateLine[] | undefined): VendorLineLike[] =>
  (lines ?? []).map((l) => ({item_id: l.item?.id ?? '0', qty: l.qty, amount: l.amount, expensed: l.expensed}))

// Значения условий для сравнения: id счетов, числа как в API ('0' - пусто)
type FlatTerms = Record<TermKey, string>
const num = (v: string | undefined): string => (v && v.trim() !== '' ? v.trim().replace(/^0+(?=\d)/, '') : '0')

function flatTerms(t: ContractTerms | undefined): FlatTerms {
  const d = t?.deposit
  const w = t?.work
  const l = t?.loan
  const v = t?.vendor
  return {
    date_end: num(t?.date_end), rate: num(d?.rate ?? l?.rate), capitalization: String(d?.capitalization ?? false),
    interest_account: refId(d?.interest_account ?? l?.interest_account), payout_account: refId(d?.payout_account),
    salary: num(w?.salary), income_account: refId(w?.income_account), amount: num(l?.amount), payments_count: num(l?.payments_count),
    repayment_kind: l?.repayment_kind_id ?? '', payment_account: refId(l?.payment_account), period_kind: l?.payment_period_kind ?? '', day_no: num(l?.payment_day_no),
    expense_account: refId(v?.expense_account), location: refId(v?.location), template: templateKey(templateLines(v?.template)),
  }
}

function flatInput(i: ContractTermsInput): FlatTerms {
  const d = i.deposit
  const w = i.work
  const l = i.loan
  const vi = i.vendor
  const id = (v: string | undefined): string => (v && v !== '0' ? v : '')
  return {
    date_end: num(i.date_end), rate: num(d?.rate ?? l?.rate), capitalization: String(d?.capitalization ?? false),
    interest_account: id(d?.interest_account_id ?? l?.interest_account_id), payout_account: id(d?.payout_account_id),
    salary: num(w?.salary), income_account: id(w?.income_account_id), amount: num(l?.amount), payments_count: num(l?.payments_count),
    repayment_kind: l?.repayment_kind_id ?? '', payment_account: id(l?.payment_account_id), period_kind: l?.payment_period_kind ?? '', day_no: num(l?.payment_day_no),
    expense_account: id(vi?.expense_account_id), location: id(vi?.location_id), template: templateKey(vi?.template ?? []),
  }
}

/** Условия вида, у которых значения различаются. */
export function changedTerms(kind: string, a: ContractTerms | undefined, b: ContractTerms | undefined): TermKey[] {
  const fa = flatTerms(a)
  const fb = flatTerms(b)
  return termKeys(kind).filter((k) => fa[k] !== fb[k])
}

/** Введенные условия, отличающиеся от текущих условий договора. */
export function changedInput(kind: string, input: ContractTermsInput, current: ContractTerms): TermKey[] {
  const fi = flatInput(input)
  const fc = flatTerms(current)
  return termKeys(kind).filter((k) => fi[k] !== fc[k])
}

// Значения полей формы изменения условий: тексты как в полях ввода ('' у счета - не выбран)
export interface TermsText {
  date_end: string
  rate: string
  capitalization: boolean
  interest_account: string
  payout_account: string
  salary: string
  income_account: string
  amount: string
  payments_count: string
  repayment_kind: string
  payment_account: string
  period_kind: string
  day_no: string
  expense_account: string
  location: string
}

// Форматы ввода и вывода: формат даты и разделитель БД, валюта договора
export interface TermsFormat {
  dateFormat: string
  decimalSeparator: string
  currency: Currency | undefined
}

const countText = (v: string | undefined): string => (v && v !== '0' ? v : '')
const minor = (v: string | undefined, fmt: TermsFormat): string => minorText(v ?? '0', fmt.currency?.denom ?? 1, fmt.decimalSeparator)

/** Условия из API -> тексты полей формы. */
export function termsText(t: ContractTerms | undefined, fmt: TermsFormat): TermsText {
  const d = t?.deposit
  const w = t?.work
  const l = t?.loan
  const v = t?.vendor
  const rate = d?.rate ?? l?.rate
  return {
    date_end: apiDateText(t?.date_end ?? '0', fmt.dateFormat), rate: rate ? rateText(rate, fmt.decimalSeparator) : '', capitalization: d?.capitalization ?? false,
    interest_account: refId(d?.interest_account ?? l?.interest_account), payout_account: refId(d?.payout_account),
    salary: minor(w?.salary, fmt), income_account: refId(w?.income_account), amount: minor(l?.amount, fmt), payments_count: countText(l?.payments_count),
    repayment_kind: l?.repayment_kind_id ?? '', payment_account: refId(l?.payment_account), period_kind: l?.payment_period_kind ?? '', day_no: countText(l?.payment_day_no),
    expense_account: refId(v?.expense_account), location: refId(v?.location),
  }
}

/** Тексты полей формы -> условия для API: блок только своего вида (блоки других видов backend не ждет); template - шаблон поставки договора с поставщиком. */
export function termsInput(kind: string, v: TermsText, fmt: TermsFormat, template: ContractVendorLineInput[] = []): ContractTermsInput {
  const denom = fmt.currency?.denom ?? 1
  const sep = fmt.decimalSeparator
  const id = (s: string): string => s || '0'
  return {
    date_end: dateTextToApi(v.date_end, fmt.dateFormat),
    deposit: kind === DEPOSIT_KIND
      ? {rate: rateValue(v.rate, sep), capitalization: v.capitalization, interest_account_id: id(v.interest_account), payout_account_id: id(v.payout_account)}
      : undefined,
    work: kind === WORK_KIND ? {salary: parseScaled(v.salary, denom, sep), income_account_id: id(v.income_account)} : undefined,
    loan: kind === LOAN_KIND
      ? {
        rate: rateValue(v.rate, sep), amount: parseScaled(v.amount, denom, sep), payments_count: v.payments_count.trim() || '0', repayment_kind_id: v.repayment_kind,
        interest_account_id: id(v.interest_account), payment_account_id: id(v.payment_account), payment_period_kind: v.period_kind, payment_day_no: v.day_no.trim() || '0',
      }
      : undefined,
    vendor: kind === VENDOR_KIND ? {expense_account_id: id(v.expense_account), location_id: id(v.location), template} : undefined,
  }
}

// Тексты для показа значений условий: подписи перечислений и «да/нет» даются снаружи (язык интерфейса)
export interface TermsDisplay extends TermsFormat {
  codeSeparator: string
  yes: string
  no: string
  repaymentLabel: (id: string) => string
  periodLabel: (id: string) => string
  // сводка шаблона поставки: число строк и их сумма (с валютой)
  templateLabel: (count: number, amount: string) => string
}

const accountText = (a: AccountRef | undefined, codeSeparator: string): string => (a && a.id !== '0' ? lineAccountText(a.full_code, a.name, codeSeparator) : '')

/** Значение условия для показа ('' - не задано). */
export function termDisplay(t: ContractTerms | undefined, key: TermKey, fmt: TermsDisplay): string {
  const d = t?.deposit
  const w = t?.work
  const l = t?.loan
  const vd = t?.vendor
  const money = (v: string | undefined): string => (v && /[1-9]/.test(v) ? formatMoney(v, fmt.currency, fmt.decimalSeparator) : '')
  switch (key) {
    case 'date_end': return apiDateText(t?.date_end ?? '0', fmt.dateFormat)
    case 'rate': {
      const r = d?.rate ?? l?.rate
      return r ? `${rateText(r, fmt.decimalSeparator)} %` : ''
    }
    case 'capitalization': return d ? (d.capitalization ? fmt.yes : fmt.no) : ''
    case 'interest_account': return accountText(d?.interest_account ?? l?.interest_account, fmt.codeSeparator)
    case 'payout_account': return accountText(d?.payout_account, fmt.codeSeparator)
    case 'salary': return money(w?.salary)
    case 'income_account': return accountText(w?.income_account, fmt.codeSeparator)
    case 'amount': return money(l?.amount)
    case 'payments_count': return countText(l?.payments_count)
    case 'repayment_kind': return l?.repayment_kind_id ? fmt.repaymentLabel(l.repayment_kind_id) : ''
    case 'payment_account': return accountText(l?.payment_account, fmt.codeSeparator)
    case 'period_kind': return l?.payment_period_kind ? fmt.periodLabel(l.payment_period_kind) : ''
    case 'day_no': return countText(l?.payment_day_no)
    case 'expense_account': return accountText(vd?.expense_account, fmt.codeSeparator)
    case 'location': return vd?.location && vd.location.id !== '0' ? [vd.location.code, vd.location.name].filter(Boolean).join(' ') : ''
    case 'template': return vd ? templateText(vd.template, fmt) : ''
  }
}

/** Сводка шаблона поставки: число строк и сумма в валюте договора ('' - строк нет). */
export function templateText(lines: readonly {amount: string}[], fmt: TermsDisplay): string {
  if (lines.length === 0) return ''
  const sum = lines.reduce((acc, l) => acc + BigInt(l.amount || '0'), 0n).toString()
  return fmt.templateLabel(lines.length, formatMoney(sum, fmt.currency, fmt.decimalSeparator))
}
