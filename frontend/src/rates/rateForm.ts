import {computed, ref, watch} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {exchangeRateService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {useDateTimeText} from '@/docform/dateTimeText'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fractionDigits, formatMinor, limitAmountInput, parseMinor} from './amount'
import {rateText} from './rateText'

export type RateFieldName = 'dateTime' | 'fromCurrency' | 'toCurrency' | 'fromAmount' | 'toAmount'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, RateFieldName> = {
  date_time: 'dateTime',
  from_currency_id: 'fromCurrency',
  to_currency_id: 'toCurrency',
  from_amount: 'fromAmount',
  to_amount: 'toAmount',
}

// Знаков дроби по умолчанию, пока валюта не распознана
const DEFAULT_DIGITS = 2

// Состояние и отправка формы курса (создание, если rate не задан, иначе изменение); без привязки к компоненту
export function useRateForm(rate: ExchangeRate | undefined, currencies: () => readonly Currency[]) {
  const {language: uiLanguage} = useI18n()
  const shell = useShell()
  const dialogs = useDialogs()

  const dateTimeText = useDateTimeText()
  dateTimeText.set(rate?.date_time)
  const fromValue = ref(rate?.from_currency?.id ?? '')
  const toValue = ref(rate?.to_currency?.id ?? '')
  const separator = (): string => shell.decimalSeparator.value
  const fromAmountValue = ref(rate?.from_currency ? formatMinor(rate.from_amount, fractionDigits(rate.from_currency.denom), separator()) : '')
  const toAmountValue = ref(rate?.to_currency ? formatMinor(rate.to_amount, fractionDigits(rate.to_currency.denom), separator()) : '')
  const busy = ref(false)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => uiLanguage.value)
  const tr = (key: string, params?: MessageParams): string => translate(uiLanguage.value, key, params)

  const find = (code: string): Currency | undefined => currencies().find((c) => c.id === code.trim())
  const fromCurrency = computed(() => find(fromValue.value))
  const toCurrency = computed(() => find(toValue.value))
  const fromDigits = computed(() => (fromCurrency.value ? fractionDigits(fromCurrency.value.denom) : DEFAULT_DIGITS))
  const toDigits = computed(() => (toCurrency.value ? fractionDigits(toCurrency.value.denom) : DEFAULT_DIGITS))

  const dateTime = editable(dateTimeText.text, 'dateTime')
  const fromCurrencyCode = editable(fromValue, 'fromCurrency', (v) => v.toUpperCase())
  const toCurrencyCode = editable(toValue, 'toCurrency', (v) => v.toUpperCase())
  const fromAmount = editable(fromAmountValue, 'fromAmount')
  const toAmount = editable(toAmountValue, 'toAmount')

  // Смена валюты может уменьшить число знаков дроби: уже введённая сумма обрезается по новой точности
  watch(fromDigits, (d) => (fromAmountValue.value = limitAmountInput(fromAmountValue.value, d, separator())))
  watch(toDigits, (d) => (toAmountValue.value = limitAmountInput(toAmountValue.value, d, separator())))

  // Подсказка о результате по введённым значениям; пустая, пока что-то не введено
  const preview = computed(() => {
    const from = fromCurrency.value
    const to = toCurrency.value
    if (!from || !to) return ''
    return rateText(
      {id: from.id, amount: parseMinor(fromAmountValue.value, fromDigits.value, separator()), denom: from.denom},
      {id: to.id, amount: parseMinor(toAmountValue.value, toDigits.value, separator()), denom: to.denom},
      separator(),
    )
  })

  // Сохранённый курс или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<ExchangeRate | undefined> {
    // нечитаемая дата не отправляется: поле помечено неверным
    if (busy.value || !dateTimeText.valid.value) return undefined
    busy.value = true
    try {
      const input = {
        date_time: dateTimeText.stamp.value ?? '0',
        from_currency_id: fromValue.value.trim(),
        to_currency_id: toValue.value.trim(),
        from_amount: parseMinor(fromAmountValue.value, fromDigits.value, separator()),
        to_amount: parseMinor(toAmountValue.value, toDigits.value, separator()),
      }
      const result = rate
        ? await exchangeRateService.updateExchangeRate({id: rate.id, rate: input})
        : await exchangeRateService.createExchangeRate(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('rates')
      return result.violations.length > 0 ? undefined : result.rate
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {
    dateTime, dateTimeValid: dateTimeText.valid, dateTimeHint: dateTimeText.hint, fromCurrency: fromCurrencyCode, toCurrency: toCurrencyCode, fromAmount, toAmount,
    fromDigits, toDigits, preview, busy, errors, generalError, tr, clear, submit,
  }
}
