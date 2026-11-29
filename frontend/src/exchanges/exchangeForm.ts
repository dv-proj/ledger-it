import {computed, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import type {AnalyticSet} from '@/api/gen/analytic'
import type {Exchange} from '@/api/gen/exchange'
import {exchangeService} from '@/api/rpc'
import {accountChoices, accountOptions, exchangeAccounts, findByCode} from '@/batches/accounts'
import {lineAccountText} from '@/batches/rows'
import {analyticSetCode as analyticSetRefCode, analyticSetChoices, analyticSetOptions, findAnalyticSet} from '@/analytics/setOptions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {useDateTimeText} from '@/docform/dateTimeText'
import type {ViolationItem} from '@/docform/violationReport'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'

export type ExchangeFieldName = 'dateTime' | 'analyticSet' | 'fromAccount' | 'fromAmount' | 'toAccount' | 'toAmount'

// Соответствие поля нарушения (backend) полю формы; "id" и прочие - общие нарушения
const FIELD_MAP: Record<string, ExchangeFieldName> = {
  date_time: 'dateTime',
  analytic_set_id: 'analyticSet',
  from_account_id: 'fromAccount',
  from_amount: 'fromAmount',
  to_account_id: 'toAccount',
  to_amount: 'toAmount',
}

// id набора аналитик, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_ANALYTIC_SET_ID = '-1'
// Знаков дроби, пока счет не выбран
const DEFAULT_DIGITS = 2

/**
 * Нарушения разноски по строкам операции ("lines[i].xxx") несут в params["exchange_field"] поле обмена, которое нужно исправить
 * (from_account_id, to_account_id, analytic_set_id): такое нарушение привязывается к этому полю формы.
 */
export function mapExchangeViolations(violations: readonly Violation[]): Violation[] {
  return violations.map((v) => {
    const field = v.params.exchange_field
    return field && field in FIELD_MAP ? {...v, field} : v
  })
}

// Состояние и отправка формы обмена (создание, если exchange не задан, иначе изменение или просмотр разнесенного); без привязки к компоненту
export function useExchangeForm(exchange: Exchange | undefined, accounts: () => readonly Account[], analyticSets: () => readonly AnalyticSet[] = () => []) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const pickable = computed(() => exchangeAccounts(options.value))
  const accountChoiceList = computed(() => accountChoices(pickable.value))
  const analyticSetOpts = computed(() => analyticSetOptions(analyticSets(), shell.codeSeparator.value))
  const analyticSetChoiceList = computed(() => analyticSetChoices(analyticSetOpts.value))

  const codeOfAccount = (a: Exchange['from_account']): string =>
    a ? (options.value.find((o) => o.id === a.id)?.code ?? lineAccountText(a.full_code, '', shell.codeSeparator.value)) : ''
  const amountText = (raw: string | undefined, a: Exchange['from_account']): string => (raw !== undefined && a?.currency ? formatScaled(raw, a.currency.denom, separator()) : '')

  const analyticSetCode = (c: Exchange['analytic_set']): string =>
    c && c.id !== '0' ? (analyticSetOpts.value.find((o) => o.id === c.id)?.code ?? analyticSetRefCode(c.code, shell.codeSeparator.value)) : ''

  const dateTimeText = useDateTimeText()
  const analyticSetValue = ref('')
  const noteValue = ref('')
  const fromAccountValue = ref('')
  const toAccountValue = ref('')
  const fromAmountValue = ref('')
  const toAmountValue = ref('')
  const busy = ref(false)
  // Обмен, уже сохраненный в этом диалоге: следующая отправка изменяет его, а не создает дубликат
  const current = ref<Exchange | undefined>(exchange)
  // Разнесенный обмен открывается только для просмотра; после отмены разноски форма переходит в режим изменения
  const posted = ref(exchange?.posted ?? false)
  const viewOnly = computed(() => posted.value)

  // Заполняет форму значениями обмена (новый обмен - текущим моментом и пустыми полями)
  function load(e: Exchange | undefined): void {
    dateTimeText.set(e?.date_time)
    analyticSetValue.value = analyticSetCode(e?.analytic_set)
    noteValue.value = e?.note ?? ''
    fromAccountValue.value = codeOfAccount(e?.from_account)
    toAccountValue.value = codeOfAccount(e?.to_account)
    fromAmountValue.value = amountText(e?.from_amount, e?.from_account)
    toAmountValue.value = amountText(e?.to_amount, e?.to_account)
    if (e) {
      current.value = e
      posted.value = e.posted
    }
  }
  load(exchange)

  const {violations, editable, errors, generalError} = useViolations(FIELD_MAP, () => language.value)
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const dateTime = editable(dateTimeText.text, 'dateTime')
  const analyticSet = editable(analyticSetValue, 'analyticSet')
  const fromAccount = editable(fromAccountValue, 'fromAccount')
  const toAccount = editable(toAccountValue, 'toAccount')
  const fromAmount = editable(fromAmountValue, 'fromAmount')
  const toAmount = editable(toAmountValue, 'toAmount')

  const fromOption = computed(() => findByCode(options.value, fromAccountValue.value))
  const toOption = computed(() => findByCode(options.value, toAccountValue.value))
  const fromCurrency = computed(() => fromOption.value?.currency)
  const toCurrency = computed(() => toOption.value?.currency)
  const fromDigits = computed(() => (fromCurrency.value ? scaledDigits(fromCurrency.value.denom) : DEFAULT_DIGITS))
  const toDigits = computed(() => (toCurrency.value ? scaledDigits(toCurrency.value.denom) : DEFAULT_DIGITS))
  // Обозначение валюты рядом с суммой: символ, при пустом символе - код
  const markOf = (c: {id: string; symbol: string} | undefined): string => (c ? c.symbol || c.id : '')
  const fromMark = computed(() => markOf(fromCurrency.value))
  const toMark = computed(() => markOf(toCurrency.value))

  // Смена счета может уменьшить число знаков дроби: введенная сумма обрезается по новой точности
  watch(fromDigits, (d) => (fromAmountValue.value = limitQtyInput(fromAmountValue.value, d, separator())))
  watch(toDigits, (d) => (toAmountValue.value = limitQtyInput(toAmountValue.value, d, separator())))

  // Полный код счета/набора аналитик по id (после создания счета или выбора в окне справочника); пусто, если такого нет
  const accountCodeOf = (id: string): string => options.value.find((o) => o.id === id)?.code ?? ''
  const analyticSetCodeOf = (id: string): string => analyticSetOpts.value.find((o) => o.id === id)?.code ?? ''

  // Отправляемые значения: суммы переводятся в минимальные единицы валюты своего счета (BigInt, без чисел с плавающей точкой)
  function buildInput() {
    return {
      date_time: dateTimeText.stamp.value ?? '0',
      analytic_set_id: analyticSetValue.value.trim() === '' ? '0' : (findAnalyticSet(analyticSetOpts.value, analyticSetValue.value)?.id ?? UNKNOWN_ANALYTIC_SET_ID),
      note: noteValue.value,
      from_account_id: fromOption.value?.id ?? '0',
      from_amount: parseScaled(fromAmountValue.value, fromCurrency.value?.denom ?? 1, separator()),
      to_account_id: toOption.value?.id ?? '0',
      to_amount: parseScaled(toAmountValue.value, toCurrency.value?.denom ?? 1, separator()),
    }
  }

  // Сохраненный обмен или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<Exchange | undefined> {
    // нечитаемая дата не отправляется: поле помечено неверным; разнесенный обмен не изменяется
    if (busy.value || viewOnly.value || !dateTimeText.valid.value) return undefined
    busy.value = true
    try {
      const input = buildInput()
      const result = current.value ? await exchangeService.updateExchange({id: current.value.id, exchange: input}) : await exchangeService.createExchange(input)
      violations.value = mapExchangeViolations(result.violations)
      if (result.violations.length > 0) return undefined
      current.value = result.exchange
      return result.exchange
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  const violationText = (v: Violation): string => {
    const res = tr(v.key, v.params)
    return res === v.key ? v.message : res
  }

  // Нарушения без поля формы: список для области сообщений
  const generalErrors = computed(() => violations.value.filter((v) => !(v.field in FIELD_MAP)).map(violationText))

  // Места нарушений для окна сводки: поле формы (имя поля API) или общее нарушение
  const violationItems = computed<ViolationItem[]>(() =>
    violations.value.map((v) => (v.field in FIELD_MAP ? {text: violationText(v), field: v.field} : {text: violationText(v)})))

  /**
   * "Сохранить и разнести": сохранение как в submit, затем PostExchange. id - сохраненный обмен (если сохранение удалось),
   * posted - разноска прошла. При нарушениях разноски обмен остается сохраненным (current), нарушения привязаны к полям.
   */
  async function submitAndPost(): Promise<{id?: string; posted: boolean}> {
    if (busy.value) return {posted: false}
    const saved = await submit()
    if (!saved) return {posted: false}
    busy.value = true
    try {
      const result = await exchangeService.postExchange({id: saved.id})
      violations.value = mapExchangeViolations(result.violations)
      if (result.violations.length > 0) return {id: saved.id, posted: false}
      return {id: saved.id, posted: true}
    } catch (err) {
      dialogs.showError(err)
      return {id: saved.id, posted: false}
    } finally {
      busy.value = false
    }
  }

  // Отмена разноски открытого обмена; при успехе форма заполняется результатом и переходит в режим изменения
  async function unpost(): Promise<boolean> {
    const e = current.value
    if (busy.value || !e || !viewOnly.value) return false
    busy.value = true
    try {
      const result = await exchangeService.unpostExchange({id: e.id})
      violations.value = mapExchangeViolations(result.violations)
      if (result.violations.length > 0) return false
      if (result.exchange) load(result.exchange)
      else posted.value = false
      return true
    } catch (err) {
      dialogs.showError(err)
      return false
    } finally {
      busy.value = false
    }
  }

  return {
    current, posted, viewOnly, unpost, violations, violationItems, generalErrors, submitAndPost, dateTime, dateTimeValid: dateTimeText.valid, dateTimeHint: dateTimeText.hint, analyticSet, note: noteValue, fromAccount, toAccount, fromAmount, toAmount,
    fromDigits, toDigits, fromMark, toMark, fromCurrency, toCurrency, accountChoices: accountChoiceList, analyticSetChoices: analyticSetChoiceList,
    accountCodeOf, analyticSetCodeOf, busy, errors, generalError, tr, buildInput, submit,
  }
}
