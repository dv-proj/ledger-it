import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import type {PeriodClose, PeriodCloseInput, PeriodClosePreview} from '@/api/gen/period_close'
import {accountService, periodCloseService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {useViolationContext} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {apiDateText, dateTextToApi} from '@/contract/dates'
import {useDialogs} from '@/dialogs/store'
import type {ViolationItem} from '@/docform/violationReport'
import {refId} from '@/docform/fields'
import {currencyLabel} from '@/format/refs'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {previewLineRows, totalsText} from './rows'

// Пауза после правки даты или счетов перед пересчетом предпросмотра
export const PREVIEW_DEBOUNCE_MS = 300
// Вид счетов капитала (ledger.KindEquity): предварительный фильтр вариантов, правило проверяет backend
const EQUITY_KIND = 'equity'

// Поле счета в строке валюты (имя поля API)
export type AccountField = 'income_account_id' | 'expense_account_id'
const ACCOUNT_RE = /^accounts\[(\d+)]\.(income_account_id|expense_account_id)$/

// Счета, выбранные пользователем для валюты; '' - не менял (берется действующий из предпросмотра)
interface AccountChoice {
  income: string
  expense: string
}

/**
 * Состояние диалога «Закрытие периода»: дата, примечание, счета капитала по валютам, предпросмотр с сервера и нарушения.
 * Первый предпросмотр запрашивается с датой 0 (конец прошлого месяца) и задает дату по умолчанию; затем правка даты или счетов
 * пересчитывает предпросмотр с паузой. Правила проверки живут на backend.
 */
export function usePeriodCloseForm() {
  const shell = useShell()
  const dialogs = useDialogs()
  const {t} = useI18n()

  const dateText = ref('')
  const note = ref('')
  const choices = reactive<Record<string, AccountChoice>>({})
  const preview = ref<PeriodClosePreview | null>(null)
  // Нарушения последнего ответа backend (предпросмотра или закрытия); новый массив после каждого ответа
  const violations = ref<readonly Violation[]>([])
  const accounts = ref<Account[]>([])
  const loading = ref(false)
  const busy = ref(false)
  let seq = 0
  let requestedKey = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  const violationContext = useViolationContext(() => accounts.value)
  const text = (v: Violation): string => violationText(v, violationContext())

  // Строки валют таблицы счетов: по строке предпросмотра; выбор пользователя - поверх действующего счета
  const accountRows = computed(() => (preview.value?.accounts ?? []).map((a, index) => {
    const id = a.currency?.id ?? ''
    const own = choices[id]
    return {
      index, currencyId: id, currency: currencyLabel(a.currency),
      income: own?.income || refId(a.income_account),
      expense: own?.expense || refId(a.expense_account),
    }
  }))

  // Варианты счетов для валюты: невиртуальные счета вида «Капитал» в этой валюте
  const options = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  function accountChoices(currencyId: string): PickerOption[] {
    return options.value
      .filter((o, i) => !o.isVirtual && o.currency?.id === currencyId && accounts.value[i]?.kind_id === EQUITY_KIND)
      .map((o) => ({value: o.id, label: o.code, detail: o.name}))
  }

  const lineRows = computed(() => previewLineRows(preview.value?.lines ?? [], {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateFormat: shell.dateFormat.value}))
  const totals = computed(() => (preview.value?.totals ?? []).map((x, i) => {
    const one = totalsText([x], shell.decimalSeparator.value)
    return {key: i, currency: x.currency?.id ?? '', income: one.income[0] ?? '', expense: one.expense[0] ?? '', result: one.result[0] ?? ''}
  }))

  // Места нарушений: дата, счета строки валюты (по индексу в предпросмотре) и общие
  const violationItems = computed<ViolationItem[]>(() => violations.value.map((v) => {
    if (v.field === 'close_date') return {text: text(v), field: 'close_date'}
    const m = ACCOUNT_RE.exec(v.field)
    return m ? {text: text(v), field: m[2]!, line: Number(m[1]) + 1} : {text: text(v)}
  }))
  const dateError = computed(() => violationItems.value.filter((x) => x.field === 'close_date').map((x) => x.text).join(' '))
  const accountError = (index: number, field: AccountField): string =>
    violationItems.value.filter((x) => x.line === index + 1 && x.field === field).map((x) => x.text).join(' ')
  const generalErrors = computed(() => violationItems.value.filter((x) => x.field === undefined).map((x) => x.text))

  // Вход запросов: дата текстом в формате БД; счета - только выбранные пользователем
  function input(): PeriodCloseInput {
    return {
      close_date: dateTextToApi(dateText.value, shell.dateFormat.value),
      accounts: Object.entries(choices).map(([currency, c]) => ({currency_id: currency, income_account_id: c.income || '0', expense_account_id: c.expense || '0'})),
      note: note.value,
    }
  }
  // Ключ пересчета: примечание на предпросмотр не влияет
  const previewKey = (): string => {
    const {close_date, accounts: list} = input()
    return JSON.stringify({close_date, list})
  }

  async function loadPreview(request: PeriodCloseInput = input()): Promise<void> {
    const n = ++seq
    requestedKey = previewKey()
    loading.value = true
    try {
      const res = await periodCloseService.previewPeriodClose(request)
      if (n !== seq) return
      preview.value = res
      violations.value = res.violations
    } catch (err) {
      if (n === seq) dialogs.showError(err)
    } finally {
      if (n === seq) loading.value = false
    }
  }

  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Первый предпросмотр - с датой 0: сервер подставляет конец прошлого месяца, она становится датой формы
  async function init(): Promise<void> {
    await Promise.all([loadAccounts(), loadPreview({close_date: '0', accounts: [], note: ''})])
    if (preview.value && dateText.value === '') {
      dateText.value = apiDateText(preview.value.close_date, shell.dateFormat.value)
      requestedKey = previewKey()
    }
  }

  function setAccount(currencyId: string, field: AccountField, id: string): void {
    const c = choices[currencyId] ?? (choices[currencyId] = {income: '', expense: ''})
    if (field === 'income_account_id') c.income = id
    else c.expense = id
  }

  // Правка даты или счетов пересчитывает предпросмотр с паузой; правка, не меняющая вход, запроса не вызывает
  watch([dateText, choices], () => {
    clearTimeout(timer)
    if (previewKey() === requestedKey) return
    timer = setTimeout(() => void loadPreview(), PREVIEW_DEBOUNCE_MS)
  }, {deep: true})
  onScopeDispose(() => clearTimeout(timer))

  // Подтверждение закрытия на дату формы
  const confirm = (): Promise<boolean> =>
    dialogs.askConfirm(t('period_close.confirm.title'), t('period_close.confirm.text', {date: dateText.value}), t('period_close.button.close'))

  // Закрытие периода (после подтверждения); результат - выполненное закрытие или undefined (нарушения, ошибка)
  async function submit(): Promise<PeriodClose | undefined> {
    if (busy.value) return undefined
    clearTimeout(timer)
    const request = input()
    busy.value = true
    // ответы предпросмотров, начатых раньше, не должны перебить нарушения закрытия
    seq++
    loading.value = false
    try {
      const res = await periodCloseService.closePeriod(request)
      if (res.violations.length > 0) {
        violations.value = res.violations
        return undefined
      }
      bumpRevision('accounts')
      return res.period_close
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {
    dateText, note, preview, violations, violationItems, accounts, loading, busy, accountRows, lineRows, totals, dateError, generalErrors,
    accountChoices, accountError, setAccount, init, loadAccounts, confirm, submit,
  }
}
