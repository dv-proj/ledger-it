import {computed, ref, watch} from 'vue'
import {currencyOption} from '@/format/refs'
import type {
  Contract, ContractDepositInput, ContractDepositStartInput, ContractInput, ContractLoanInput, ContractResult, ContractVendorInput, ContractWorkInput,
} from '@/api/gen/contract'
import type {AnalyticSet} from '@/api/gen/analytic'
import type {Currency, Violation} from '@/api/gen/common'
import {contractService, databaseService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {ANALYTIC_SET_REVISIONS, analyticSetCode, analyticSetIdChoices, listAllAnalyticSets} from '@/analytics/setOptions'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {formatMoney, formatScaled, parseScaled, scaledDigits} from '@/format/scaled'
import {useEnums} from '@/enums/store'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {DEPOSIT_KIND, LOAN_KIND, LOAN_PAYMENT_RULE, VENDOR_KIND, WORK_KIND} from './amend'
import {useContractAccounts} from './accounts'
import {apiDateText, dateTextToApi} from './dates'
import {useKindOperations} from './kindOperations'
import {rateText, rateValue} from './rate'
import {enumLabel} from './labels'
import {isUnplannedOperation} from './operationRows'
import {type RemindRuleRow, useRemindRules} from './remindRules'
import {useVendorLines} from './vendorLines'

export type ContractFieldName =
  | 'analyticSet' | 'currency' | 'date_start' | 'date_end' | 'rate' | 'deposit_account' | 'interest_account' | 'payout_account'
  | 'salary' | 'income_account' | 'amount' | 'payments_count' | 'repayment_kind' | 'loan_account' | 'payment_account' | 'start_amount' | 'start_account'
  | 'balance_account' | 'expense_account' | 'location'

// Соответствие поля нарушения (backend) полю формы; "deposit", "loan" (параметры вида в целом), "deposit_start" (начальный взнос в целом)
// и contract_terms_locked - общее сообщение
const FIELD_MAP: Record<string, ContractFieldName> = {
  analytic_set_id: 'analyticSet', currency_id: 'currency', date_start: 'date_start', date_end: 'date_end',
  'deposit.rate': 'rate', 'deposit.deposit_account_id': 'deposit_account', 'deposit.interest_account_id': 'interest_account', 'deposit.payout_account_id': 'payout_account',
  'work.salary': 'salary', 'work.income_account_id': 'income_account',
  'loan.rate': 'rate', 'loan.amount': 'amount', 'loan.payments_count': 'payments_count', 'loan.repayment_kind_id': 'repayment_kind',
  'loan.loan_account_id': 'loan_account', 'loan.interest_account_id': 'interest_account', 'loan.payment_account_id': 'payment_account',
  'deposit_start.amount': 'start_amount', 'deposit_start.account_id': 'start_account',
  'vendor.balance_account_id': 'balance_account', 'vendor.expense_account_id': 'expense_account', 'vendor.location_id': 'location',
}

// Операция договора с поставщиком, которую планируют правила напоминаний (единственная)
export const VENDOR_REMIND_OPERATION = 'delivery'

// Баланс договора с поставщиком для показа: сумма с валютой и пометкой (аванс или долг); debt - долг (подсвечивается)
export interface VendorBalance {
  text: string
  debt: boolean
}

/** Баланс договора с поставщиком: больше 0 - аванс поставщику, меньше 0 - долг перед ним (сумма показывается без знака). */
export function vendorBalance(c: Contract, decimalSeparator: string, tr: (key: string, params?: MessageParams) => string): VendorBalance {
  const debt = c.balance.startsWith('-')
  const abs = c.balance.replace(/^-/, '')
  const amount = formatMoney(abs, c.currency, decimalSeparator)
  if (!/[1-9]/.test(abs)) return {text: amount, debt: false}
  return {text: tr(debt ? 'contract.vendor.balance_debt' : 'contract.vendor.balance_advance', {amount}), debt}
}

export {DEPOSIT_KIND, LOAN_KIND, VENDOR_KIND, WORK_KIND}

// Итог сохранения: договор сохранен (contract) и правила напоминаний сохранены (done)
export interface ContractSubmitResult {
  contract?: Contract
  done: boolean
}

// Состояние и отправка формы договора (создание, если edited не задан); без привязки к компоненту.
// Вид договора задан при открытии (newKind - у нового, вид договора - у изменяемого) и в форме не меняется: у каждого вида свой диалог.
// Правила проверки живут на backend: форма отправляет значения и показывает нарушения.
export function useContractForm(edited: Contract | undefined, newKind = '') {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const current = ref<Contract | undefined>(edited)
  const analyticSetValue = ref(refId(edited?.analytic_set))
  const kindValue = edited?.kind?.id ?? newKind
  const currencyValue = ref(edited?.currency?.id ?? '')
  const dateStartValue = ref(apiDateText(edited?.date_start ?? '0', shell.dateFormat.value))
  const dateEndValue = ref(apiDateText(edited?.date_end ?? '0', shell.dateFormat.value))
  const noteValue = ref(edited?.note ?? '')
  const busy = ref(false)
  // Параметры вклада: ставка текстом в процентах, признак капитализации, три счета ('' - не выбран)
  const dep = edited?.deposit
  // Реквизиты трудового договора: оклад (на руки в месяц) и счет доходов; кредита - ставка, сумма, число платежей, вид погашения, три счета
  const work = edited?.work
  const loan = edited?.loan
  // Договор с поставщиком: счет баланса, счет издержек, склад получения ('' - не задан), шаблон поставки
  const vendor = edited?.vendor
  const denom = (): number => currencies.value.find((c) => c.id === currencyValue.value)?.denom ?? edited?.currency?.denom ?? 1
  const editedDenom = edited?.currency?.denom ?? 1
  const editedRate = dep?.rate ?? loan?.rate
  const rateValueText = ref(editedRate ? rateText(editedRate, shell.decimalSeparator.value) : '')
  const capitalization = ref(dep?.capitalization ?? false)
  const depositAccountValue = ref(refId(dep?.deposit_account))
  const interestAccountValue = ref(refId(dep?.interest_account ?? loan?.interest_account))
  const payoutAccountValue = ref(refId(dep?.payout_account))
  const salaryValue = ref(minorText(work?.salary ?? '0', editedDenom, shell.decimalSeparator.value))
  const incomeAccountValue = ref(refId(work?.income_account))
  const amountValue = ref(minorText(loan?.amount ?? '0', editedDenom, shell.decimalSeparator.value))
  const paymentsCountValue = ref(loan && loan.payments_count !== '0' ? loan.payments_count : '')
  const repaymentKindValue = ref(loan?.repayment_kind_id ?? '')
  const loanAccountValue = ref(refId(loan?.loan_account))
  const paymentAccountValue = ref(refId(loan?.payment_account))
  // Возобновляемая линия (кредитная карта, овердрафт): сумма - лимит, долг - остаток счета кредита
  const revolving = ref(loan?.revolving ?? false)
  // Начальный взнос нового вклада: сумма, счет списания и признак «открыть и пополнить» (открытие и пополнение вместе с договором)
  const startAmountValue = ref('')
  const startAccountValue = ref('')
  const startOpen = ref(false)
  const balanceAccountValue = ref(refId(vendor?.balance_account))
  const expenseAccountValue = ref(refId(vendor?.expense_account))
  const locationValue = ref(refId(vendor?.location))

  const analyticSets = ref<AnalyticSet[]>([])
  const currencies = ref<Currency[]>([])
  const enums = useEnums()

  const {clear, editable, errors, violations} = useViolations(FIELD_MAP, () => language.value)
  const analyticSet = editable(analyticSetValue, 'analyticSet')
  const currency = editable(currencyValue, 'currency')
  const dateStart = editable(dateStartValue, 'date_start')
  const dateEnd = editable(dateEndValue, 'date_end')
  const note = noteValue
  const rate = editable(rateValueText, 'rate')
  const depositAccount = editable(depositAccountValue, 'deposit_account')
  const interestAccount = editable(interestAccountValue, 'interest_account')
  const payoutAccount = editable(payoutAccountValue, 'payout_account')
  const salary = editable(salaryValue, 'salary')
  const incomeAccount = editable(incomeAccountValue, 'income_account')
  const amount = editable(amountValue, 'amount')
  const paymentsCount = editable(paymentsCountValue, 'payments_count')
  const repaymentKind = editable(repaymentKindValue, 'repayment_kind')
  const loanAccount = editable(loanAccountValue, 'loan_account')
  const paymentAccount = editable(paymentAccountValue, 'payment_account')
  const startAmount = editable(startAmountValue, 'start_amount')
  const startAccount = editable(startAccountValue, 'start_account')
  const balanceAccount = editable(balanceAccountValue, 'balance_account')
  const expenseAccount = editable(expenseAccountValue, 'expense_account')
  const location = editable(locationValue, 'location')
  const isDeposit = computed(() => kindValue === DEPOSIT_KIND)
  const isWork = computed(() => kindValue === WORK_KIND)
  const isLoan = computed(() => kindValue === LOAN_KIND)
  const isVendor = computed(() => kindValue === VENDOR_KIND)
  // Начальный взнос - только при создании вклада (пока договор не сохранен)
  const canStart = computed(() => !current.value && isDeposit.value)
  // Знак валюты договора у сумм (оклад, сумма кредита)
  const currencyMark = computed(() => {
    const c = currencies.value.find((x) => x.id === currencyValue.value) ?? (edited?.currency?.id === currencyValue.value ? edited.currency : undefined)
    return c ? c.symbol || c.id : ''
  })
  // Знаков дроби у сумм в валюте договора
  const digits = computed(() => scaledDigits(denom()))
  // Виды погашения кредита - из кэша перечислений
  const repaymentKindChoices = computed(() => enums.contractRepaymentKinds.value.map((k) => ({id: k.id, label: enumLabel('contract_repayment_kind', k)})))

  // Счета параметров вида - любой валюты: счет в другой валюте backend не сохраняет (запрещающее нарушение)
  const accounts = useContractAccounts()
  for (const a of [
    dep?.deposit_account, dep?.interest_account, dep?.payout_account, work?.income_account, loan?.loan_account, loan?.interest_account, loan?.payment_account,
    vendor?.balance_account, vendor?.expense_account,
  ]) accounts.seed(a)
  // Счета договора с поставщиком - в валюте договора
  const currencyAccounts = computed(() => accounts.choicesIn(currencyValue.value))

  // Склады и ТМЦ шаблона поставки (загружаются, когда выбран вид «С поставщиком»)
  const refs = useDocReferences()
  refs.seedLocation(vendor?.location)
  const contractCurrency = (): Currency | undefined => currencies.value.find((c) => c.id === currencyValue.value) ?? (edited?.currency?.id === currencyValue.value ? edited.currency : undefined)

  // Вид и валюта договора с операциями менять нельзя (правило backend; здесь только удобство)
  const locked = computed(() => !!current.value?.has_operations)
  // После открытия условия меняются только операцией «Изменение условий»: в диалоге меняются примечание и напоминания
  const termsLocked = computed(() => !!current.value && current.value.state?.id !== 'draft')
  // Счет баланса договора с поставщиком: блокировку (и после открытия) определяет backend
  const balanceAccountLocked = computed(() => !!current.value?.vendor?.balance_account_locked)
  // «Изменить условия» - у открытого договора
  const canAmend = computed(() => current.value?.state?.id === 'open')

  // Правила напоминаний: операции - разрешенные виду договора, кроме открытия, закрытия и изменения условий
  const kindOps = useKindOperations()
  void kindOps.load(kindValue)
  // У договора с поставщиком напоминания - только для поставки
  const remindOperationChoices = computed(() => kindOps.of(kindValue)
    .filter((o) => !isUnplannedOperation(o.id) && (!isVendor.value || o.id === VENDOR_REMIND_OPERATION))
    .map((o) => ({id: o.id, label: enumLabel('contract_operation', o)})))
  const rules = useRemindRules(edited?.remind_rules ?? [], tr)

  // Шаблон поставки договора с поставщиком: после открытия меняется только изменением условий
  const template = useVendorLines({
    items: refs, currency: contractCurrency, prefix: 'vendor.template', violations, tr, editable: () => isVendor.value && !termsLocked.value,
  })
  template.load(vendor?.template ?? [])
  // Баланс договора с поставщиком (у сохраненного договора)
  const balance = computed(() => (current.value?.vendor ? vendorBalance(current.value, shell.decimalSeparator.value, tr) : undefined))
  // Общие сообщения: нарушения без поля формы и не по строкам шаблона
  const generalError = computed(() => violations.value.filter((v) => !(v.field in FIELD_MAP) && !template.owns(v)).map(violationText).join(' '))
  // Правило «Платежа» кредита - условие (периодичность платежей): после открытия меняется только операцией
  const ruleLocked = (row: RemindRuleRow): boolean => termsLocked.value && isLoan.value && row.operation === LOAN_PAYMENT_RULE
  // Операции для строки правил: у закрытого правила - все (только для показа), иначе без «Платежа», пока условия закрыты
  const ruleOperationChoices = (row: RemindRuleRow) => (ruleLocked(row) || !(termsLocked.value && isLoan.value)
    ? remindOperationChoices.value
    : remindOperationChoices.value.filter((o) => o.id !== LOAN_PAYMENT_RULE))
  // Состояние показывается только для чтения: новый договор - черновик
  const stateLabel = computed(() => (current.value?.state ? enumLabel('contract_state', current.value.state) : tr('contract_state.draft')))

  // Затравка записями договора: подписи видны до окончания загрузки справочников
  const seededAnalyticSet: PickerOption[] = edited?.analytic_set && edited.analytic_set.id !== '0'
    ? [{value: edited.analytic_set.id, label: analyticSetCode(edited.analytic_set.code, shell.codeSeparator.value), detail: edited.analytic_set.name}]
    : []
  const seededCurrency: PickerOption[] = edited?.currency ? [{value: edited.currency.id, label: edited.currency.id, detail: edited.currency.name}] : []
  const merge = (list: PickerOption[], seeded: PickerOption[]): PickerOption[] => [...list, ...seeded.filter((s) => !list.some((o) => o.value === s.value))]

  const analyticSetChoices = computed(() => merge(analyticSetIdChoices(analyticSets.value, shell.codeSeparator.value), seededAnalyticSet))
  const currencyChoices = computed(() => merge(currencies.value.map(currencyOption), seededCurrency))
  // Название вида для заголовка диалога
  const kindLabel = computed(() => enumLabel('contract_kind', edited?.kind ?? {id: kindValue, label: ''}))

  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  // Справочники перечитываются и при смене их ревизии
  const loadAnalyticSets = reloadOnRevision(ANALYTIC_SET_REVISIONS,
    (): Promise<void> => guarded(async () => void (analyticSets.value = await listAllAnalyticSets())))
  const loadCurrencies = reloadOnRevision('currencies',
    (): Promise<void> => guarded(async () => void (currencies.value = (await databaseService.listDatabaseCurrencies({})).currencies)))
  // Подписи перечислений договоров (вид, операции, виды погашения) - из кэша; он догружается, если пуст
  const loadEnums = async (): Promise<void> => {
    if (!enums.loaded.value) await enums.load()
  }
  const loadAll = (): void => void Promise.all([loadAnalyticSets(), loadCurrencies(), loadEnums(), accounts.load()])
  watch(isVendor, (v) => void (v && Promise.all([refs.loadLocations(), refs.loadItems()])), {immediate: true})

  const sep = (): string => shell.decimalSeparator.value
  // Параметры вида уходят только у своего вида: вклад, работа, кредит
  function buildDeposit(): ContractDepositInput | undefined {
    if (!isDeposit.value) return undefined
    return {
      rate: rateValue(rateValueText.value, sep()), capitalization: capitalization.value,
      deposit_account_id: depositAccountValue.value || '0', interest_account_id: interestAccountValue.value || '0', payout_account_id: payoutAccountValue.value || '0',
    }
  }
  function buildWork(): ContractWorkInput | undefined {
    if (!isWork.value) return undefined
    return {salary: parseScaled(salaryValue.value, denom(), sep()), income_account_id: incomeAccountValue.value || '0'}
  }
  function buildLoan(): ContractLoanInput | undefined {
    if (!isLoan.value) return undefined
    return {
      rate: rateValue(rateValueText.value, sep()), amount: parseScaled(amountValue.value, denom(), sep()), payments_count: paymentsCountValue.value.trim() || '0',
      repayment_kind_id: repaymentKindValue.value, loan_account_id: loanAccountValue.value || '0', interest_account_id: interestAccountValue.value || '0',
      payment_account_id: paymentAccountValue.value || '0', revolving: revolving.value,
    }
  }

  function buildVendor(): ContractVendorInput | undefined {
    if (!isVendor.value) return undefined
    return {
      balance_account_id: balanceAccountValue.value || '0', expense_account_id: expenseAccountValue.value || '0', location_id: locationValue.value || '0',
      template: template.input(),
    }
  }

  // Начальная сумма вклада в минимальных единицах валюты договора; '0' - не задана
  const startMinor = (): string => (canStart.value ? parseScaled(startAmountValue.value, denom(), sep()) : '0')

  // Начальный взнос уходит при отмеченном «открыть и пополнить» (сумму и счет проверяет backend); без отметки не отправляется
  function buildDepositStart(): ContractDepositStartInput | undefined {
    if (!canStart.value || !startOpen.value) return undefined
    return {amount: startMinor(), account_id: startAccountValue.value || '0', note: ''}
  }

  // Примечание договора; начальная сумма без «открыть и пополнить» дописывается к нему текстом, чтобы не потеряться
  function buildNote(): string {
    const minor = startMinor()
    if (startOpen.value || !/^[1-9]/.test(minor)) return noteValue.value
    const mark = currencyMark.value
    const amountText = formatScaled(minor, denom(), sep(), true) + (mark ? ` ${mark}` : '')
    const text = tr('contract.deposit.start_note', {amount: amountText})
    return noteValue.value.trim() ? `${noteValue.value.trimEnd()}; ${text}` : text
  }

  function buildInput(): ContractInput {
    return {
      analytic_set_id: analyticSetValue.value || '0', kind_id: kindValue, currency_id: currencyValue.value,
      date_start: dateTextToApi(dateStartValue.value, shell.dateFormat.value), date_end: dateTextToApi(dateEndValue.value, shell.dateFormat.value), note: buildNote(),
      deposit: buildDeposit(), work: buildWork(), loan: buildLoan(), vendor: buildVendor(),
    }
  }

  // Текст нарушения на языке интерфейса (без перевода - английское сообщение backend)
  const violationText = (v: Violation): string => {
    const res = tr(v.key, v.params)
    return res === v.key ? v.message : res
  }

  // Отправляет договор; confirm - пользователь подтвердил предупреждения (несогласованные значения сохраняются)
  const send = (input: ContractInput, start: ContractDepositStartInput | undefined, confirm: boolean): Promise<ContractResult> => (current.value
    ? contractService.updateContract({id: current.value.id, contract: input, confirm_warnings: confirm})
    : contractService.createContract({contract: input, confirm_warnings: confirm, deposit_start: start}))

  // Сохраняет договор, затем заменяет его правила напоминаний. Нарушения договора или правил показываются, диалог остается открытым;
  // если договор сохранен, а правила отвергнуты, следующая попытка изменяет уже сохраненный договор (current).
  // Предупреждения backend (несогласованные счета, даты) показываются у полей и в окне подтверждения: договор сохраняется только
  // после согласия пользователя, при отказе диалог остается открытым. С начальным взносом предупреждения не подтверждаются (открытие
  // вклада запрещают и они): они показываются у полей
  async function submit(): Promise<ContractSubmitResult> {
    if (busy.value) return {done: false}
    busy.value = true
    try {
      const input = buildInput()
      const start = buildDepositStart()
      let result = await send(input, start, false)
      if (!result.contract && result.violations.length === 0 && result.warnings.length > 0) {
        violations.value = result.warnings
        if (start) return {done: false}
        const list = result.warnings.map((v) => '• ' + violationText(v)).join('\n')
        const ok = await dialogs.askConfirm(tr('contract.save_warnings.title'), tr('contract.save_warnings.text', {warnings: list}), tr('contract.save_warnings.confirm'))
        if (!ok) return {done: false}
        result = await send(input, start, true)
      }
      violations.value = [...result.violations, ...result.warnings]
      if (result.violations.length > 0) return {done: false}
      const saved = result.contract ?? current.value
      if (!saved) return {done: false}
      // Примечание - сохраненное (с дописанной начальной суммой): следующая попытка изменяет уже сохраненный договор
      if (result.contract) noteValue.value = result.contract.note
      current.value = saved
      const {rules: list, keys} = rules.buildInput()
      const replaced = await contractService.replaceContractRemindRules({contract_id: saved.id, rules: list})
      if (replaced.violations.length > 0) {
        rules.setViolations(replaced.violations, keys)
        return {contract: saved, done: false}
      }
      rules.load(replaced.rules)
      return {contract: saved, done: true}
    } catch (err) {
      dialogs.showError(err)
      return {contract: current.value !== edited ? current.value : undefined, done: false}
    } finally {
      busy.value = false
    }
  }

  return {
    current, kind: kindValue, kindLabel, analyticSet, currency, dateStart, dateEnd, note, locked, termsLocked, balanceAccountLocked, canAmend, stateLabel, busy, errors, generalError, tr, clear,
    rate, capitalization, depositAccount, interestAccount, payoutAccount, isDeposit, accounts, remindOperationChoices, ruleOperationChoices, ruleLocked, rules,
    startAmount, startAccount, startOpen, canStart,
    salary, incomeAccount, isWork, amount, paymentsCount, repaymentKind, repaymentKindChoices, loanAccount, paymentAccount, revolving, isLoan, currencyMark, digits,
    balanceAccount, expenseAccount, location, isVendor, currencyAccounts, refs, template, balance,
    analyticSetChoices, currencyChoices, loadAnalyticSets, loadCurrencies, loadAll, buildInput, submit,
  }
}
