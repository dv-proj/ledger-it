import {computed, onScopeDispose, ref, watch} from 'vue'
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
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {previewLineRows, totalsText} from './rows'

// Пауза после правки даты или счетов перед пересчетом предпросмотра
export const PREVIEW_DEBOUNCE_MS = 300
// Вид счетов капитала (ledger.KindEquity): предварительный фильтр вариантов, правило проверяет backend
const EQUITY_KIND = 'equity'

// Поле счета итога (имя поля API)
export type AccountField = 'income_account_id' | 'expense_account_id'
const HEADER_FIELDS: readonly string[] = ['close_date', 'income_account_id', 'expense_account_id']

/**
 * Состояние диалога «Закрытие периода»: дата, примечание, счета итогов доходов и расходов, предпросмотр с сервера и нарушения.
 * Первый предпросмотр запрашивается с датой 0 (конец прошлого месяца) и задает дату по умолчанию; затем правка даты или счетов
 * пересчитывает предпросмотр с паузой. Правила проверки живут на backend.
 */
export function usePeriodCloseForm() {
  const shell = useShell()
  const dialogs = useDialogs()
  const {t} = useI18n()

  const dateText = ref('')
  const note = ref('')
  // Счета итогов; '' - не задан (сервер берет сохраненный)
  const incomeAccount = ref('')
  const expenseAccount = ref('')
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

  // Варианты счетов итогов: счета вида «Капитал» (виртуальные тоже, любая валюта)
  const options = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  const accountChoices = computed<PickerOption[]>(() => options.value
    .filter((_, i) => accounts.value[i]?.kind_id === EQUITY_KIND)
    .map((o) => ({value: o.id, level: o.level, label: o.code, detail: o.name})))

  const lineRows = computed(() => previewLineRows(preview.value?.lines ?? [], t('period_close.new_account'), {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateFormat: shell.dateFormat.value}))
  const totals = computed(() => (preview.value?.totals ?? []).map((x, i) => {
    const one = totalsText([x], shell.decimalSeparator.value)
    return {key: i, currency: x.currency?.id ?? '', income: one.income[0] ?? '', expense: one.expense[0] ?? '', result: one.result[0] ?? ''}
  }))

  // Места нарушений: дата, счета итогов и общие
  const violationItems = computed<ViolationItem[]>(() => violations.value.map((v) =>
    HEADER_FIELDS.includes(v.field) ? {text: text(v), field: v.field} : {text: text(v)}))
  const fieldError = (field: string): string => violationItems.value.filter((x) => x.field === field).map((x) => x.text).join(' ')
  const dateError = computed(() => fieldError('close_date'))
  const accountError = (field: AccountField): string => fieldError(field)
  const generalErrors = computed(() => violationItems.value.filter((x) => x.field === undefined).map((x) => x.text))
  // Предупреждения предпросмотра (неразнесенные документы в периоде): закрытию не мешают
  const warnings = computed(() => (preview.value?.warnings ?? []).map(text))

  // Вход запросов: дата текстом в формате БД; счета итогов ('0' - сохраненный)
  function input(): PeriodCloseInput {
    return {
      close_date: dateTextToApi(dateText.value, shell.dateFormat.value),
      income_account_id: incomeAccount.value || '0',
      expense_account_id: expenseAccount.value || '0',
      note: note.value,
    }
  }
  // Ключ пересчета: примечание на предпросмотр не влияет
  const previewKey = (): string => {
    const {close_date, income_account_id, expense_account_id} = input()
    return JSON.stringify({close_date, income_account_id, expense_account_id})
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

  // Первый предпросмотр - с датой 0 и сохраненными счетами: его дата и действующие счета становятся значениями формы
  async function init(): Promise<void> {
    await Promise.all([loadAccounts(), loadPreview({close_date: '0', income_account_id: '0', expense_account_id: '0', note: ''})])
    if (preview.value && dateText.value === '') {
      dateText.value = apiDateText(preview.value.close_date, shell.dateFormat.value)
      incomeAccount.value = refId(preview.value.income_account)
      expenseAccount.value = refId(preview.value.expense_account)
      requestedKey = previewKey()
    }
  }

  // Правка даты или счетов пересчитывает предпросмотр с паузой; правка, не меняющая вход, запроса не вызывает
  watch([dateText, incomeAccount, expenseAccount], () => {
    clearTimeout(timer)
    if (previewKey() === requestedKey) return
    timer = setTimeout(() => void loadPreview(), PREVIEW_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  // Подтверждение закрытия на дату формы; предупреждения предпросмотра повторяются в тексте
  function confirm(): Promise<boolean> {
    let message = t('period_close.confirm.text', {date: dateText.value})
    if (warnings.value.length > 0) {
      message += '\n' + t('period_close.confirm.warnings', {warnings: warnings.value.map((w) => '• ' + w).join('\n')})
    }
    return dialogs.askConfirm(t('period_close.confirm.title'), message, t('period_close.button.close'))
  }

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
    dateText, note, incomeAccount, expenseAccount, preview, violations, violationItems, accounts, loading, busy, lineRows, totals, dateError, generalErrors, warnings,
    accountChoices, accountError, init, loadAccounts, confirm, submit,
  }
}
