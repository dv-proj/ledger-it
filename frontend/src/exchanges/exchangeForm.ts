import {computed, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Exchange} from '@/api/gen/exchange'
import {exchangeService} from '@/api/rpc'
import {accountChoices, accountOptions, exchangeAccounts, findByCode} from '@/batches/accounts'
import {lineAccountText} from '@/batches/rows'
import {counterpartyChoices, counterpartyOptions, findCounterparty} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {parseDateTime, parseStamp, toStamp} from '@/format/datetime'
import {formatScaled, limitQtyInput, parseScaled, scaledDigits} from '@/format/scaled'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'

export type ExchangeFieldName = 'dateTime' | 'counterparty' | 'fromAccount' | 'fromAmount' | 'toAccount' | 'toAmount'

// Соответствие поля нарушения (backend) полю формы; "id" и прочие - общие нарушения
const FIELD_MAP: Record<string, ExchangeFieldName> = {
  date_time: 'dateTime',
  counterparty_id: 'counterparty',
  from_account_id: 'fromAccount',
  from_amount: 'fromAmount',
  to_account_id: 'toAccount',
  to_amount: 'toAmount',
}

// id контрагента, которого нет: нераспознанный ввод backend отвергнет нарушением, а не молча сбросит выбор
const UNKNOWN_COUNTERPARTY_ID = '-1'
// Дата, которую backend гарантированно отвергнет: нераспознанный ввод не должен превращаться в "сейчас"
const INVALID_STAMP = '1'
// Знаков дроби, пока счет не выбран
const DEFAULT_DIGITS = 2

/**
 * Нарушения разноски по строкам операции ("lines[i].xxx") несут в params["exchange_field"] поле обмена, которое нужно исправить
 * (from_account_id, to_account_id, counterparty_id): такое нарушение привязывается к этому полю формы.
 */
export function mapExchangeViolations(violations: readonly Violation[]): Violation[] {
  return violations.map((v) => {
    const field = v.params.exchange_field
    return field && field in FIELD_MAP ? {...v, field} : v
  })
}

// Состояние и отправка формы обмена (создание, если exchange не задан, иначе изменение); без привязки к компоненту
export function useExchangeForm(exchange: Exchange | undefined, accounts: () => readonly Account[], counterparties: () => readonly Counterparty[] = () => []) {
  const {language} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value

  const options = computed(() => accountOptions(accounts(), shell.codeSeparator.value))
  const pickable = computed(() => exchangeAccounts(options.value))
  const accountChoiceList = computed(() => accountChoices(pickable.value))
  const counterpartyOpts = computed(() => counterpartyOptions(counterparties(), shell.codeSeparator.value))
  const counterpartyChoiceList = computed(() => counterpartyChoices(counterpartyOpts.value))

  const codeOfAccount = (a: Exchange['from_account']): string =>
    a ? (options.value.find((o) => o.id === a.id)?.code ?? lineAccountText(a.full_code, '', shell.codeSeparator.value)) : ''
  const amountText = (raw: string | undefined, a: Exchange['from_account']): string => (raw !== undefined && a?.currency ? formatScaled(raw, a.currency.denom, separator()) : '')

  const initial = parseStamp(exchange?.date_time ?? '') ?? new Date()
  const dateValue = ref(shell.formatDate(initial))
  const timeValue = ref(shell.formatTime(initial))
  const counterpartyValue = ref(
    exchange?.counterparty && exchange.counterparty.id !== '0'
      ? (counterpartyOpts.value.find((o) => o.id === exchange.counterparty?.id)?.code ?? lineAccountText(exchange.counterparty.full_code, '', shell.codeSeparator.value))
      : '',
  )
  const noteValue = ref(exchange?.note ?? '')
  const fromAccountValue = ref(codeOfAccount(exchange?.from_account))
  const toAccountValue = ref(codeOfAccount(exchange?.to_account))
  const fromAmountValue = ref(amountText(exchange?.from_amount, exchange?.from_account))
  const toAmountValue = ref(amountText(exchange?.to_amount, exchange?.to_account))
  const busy = ref(false)
  // Обмен, уже сохраненный в этом диалоге: следующая отправка изменяет его, а не создает дубликат
  const current = ref<Exchange | undefined>(exchange)

  const {violations, editable, errors, generalError} = useViolations(FIELD_MAP, () => language.value)
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const date = editable(dateValue, 'dateTime')
  const time = editable(timeValue, 'dateTime')
  const counterparty = editable(counterpartyValue, 'counterparty')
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

  // Полный код счета/контрагента по id (после создания счета или выбора в окне справочника); пусто, если такого нет
  const accountCodeOf = (id: string): string => options.value.find((o) => o.id === id)?.code ?? ''
  const counterpartyCodeOf = (id: string): string => counterpartyOpts.value.find((o) => o.id === id)?.code ?? ''

  // Отправляемые значения: суммы переводятся в минимальные единицы валюты своего счета (BigInt, без чисел с плавающей точкой)
  function buildInput() {
    const moment = parseDateTime(dateValue.value, timeValue.value, shell.dateFormat.value, shell.timeFormat.value)
    return {
      date_time: moment ? toStamp(moment) : INVALID_STAMP,
      counterparty_id: counterpartyValue.value.trim() === '' ? '0' : (findCounterparty(counterpartyOpts.value, counterpartyValue.value)?.id ?? UNKNOWN_COUNTERPARTY_ID),
      note: noteValue.value,
      from_account_id: fromOption.value?.id ?? '0',
      from_amount: parseScaled(fromAmountValue.value, fromCurrency.value?.denom ?? 1, separator()),
      to_account_id: toOption.value?.id ?? '0',
      to_amount: parseScaled(toAmountValue.value, toCurrency.value?.denom ?? 1, separator()),
    }
  }

  // Сохраненный обмен или undefined (нарушения показаны у полей либо показана ошибка); при нарушениях диалог остается открытым
  async function submit(): Promise<Exchange | undefined> {
    if (busy.value) return undefined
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

  // Нарушения без поля формы: список для области сообщений
  const generalErrors = computed(() =>
    violations.value.filter((v) => !(v.field in FIELD_MAP)).map((v) => {
      const res = tr(v.key, v.params)
      return res === v.key ? v.message : res
    }))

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

  return {
    current, generalErrors, submitAndPost, date, time, counterparty, note: noteValue, fromAccount, toAccount, fromAmount, toAmount,
    fromDigits, toDigits, fromMark, toMark, fromCurrency, toCurrency, accountChoices: accountChoiceList, counterpartyChoices: counterpartyChoiceList,
    accountCodeOf, counterpartyCodeOf, busy, errors, generalError, tr, buildInput, submit,
  }
}
