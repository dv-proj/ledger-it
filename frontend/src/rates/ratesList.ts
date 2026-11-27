import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import {currencyCode} from '@/format/refs'
import type {Currency, Violation} from '@/api/gen/common'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import {databaseService, exchangeRateService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {parseDate} from '@/format/datetime'
import {t, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fractionDigits, formatMinor} from './amount'
import {defaultDateRange} from './defaultRange'
import {EMPTY_FILTER, type RateFilter, toListRequest} from './filter'
import {rateText} from './rateText'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const FILTER_DEBOUNCE_MS = 250

// Строка таблицы курсов: все значения уже отформатированы по настройкам БД
export interface RateRow {
  id: string
  dateTime: string
  fromCurrency: string
  toCurrency: string
  fromAmount: string
  toAmount: string
  rate: string
}

/** Курс -> строка таблицы; сервер отдаёт обе валюты, но при их отсутствии строка остаётся пустой по валюте. */
export function toRow(rate: ExchangeRate, separator: string, dateTime: (stamp: string) => string): RateRow {
  const from = rate.from_currency
  const to = rate.to_currency
  const fromDigits = fractionDigits(from?.denom ?? 1)
  const toDigits = fractionDigits(to?.denom ?? 1)
  return {
    id: rate.id,
    dateTime: dateTime(rate.date_time),
    fromCurrency: currencyCode(from),
    toCurrency: currencyCode(to),
    fromAmount: formatMinor(rate.from_amount, fromDigits, separator, true),
    toAmount: formatMinor(rate.to_amount, toDigits, separator, true),
    rate: from && to
      ? rateText({id: from.id, amount: rate.from_amount, denom: from.denom}, {id: to.id, amount: rate.to_amount, denom: to.denom}, separator)
      : '',
  }
}

// Состояние окна курсов: фильтр, список с сервера (фильтрует backend), выбранная строка, справочник валют
export function useRatesList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const filter = reactive<RateFilter>({...EMPTY_FILTER})
  reformatFilterDatesOnFormatChange(filter)
  const rates = ref<ExchangeRate[]>([])
  const currencies = ref<Currency[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  let loadSeq = 0
  // Фильтр, по которому список запрошен последним: правка, не меняющая его, повторного запроса не вызывает
  let loadedKey = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  const rows = computed(() => rates.value.map((r) => toRow(r, shell.decimalSeparator.value, shell.formatDateTime)))
  const selected = computed(() => rates.value.find((r) => r.id === selectedId.value))

  // Подсветка непустой даты, не соответствующей формату БД
  const invalid = (text: string): boolean => text.trim() !== '' && !parseDate(text, shell.dateFormat.value)
  const dateFromInvalid = computed(() => invalid(filter.dateFrom))
  const dateToInvalid = computed(() => invalid(filter.dateTo))

  // Загружает список по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать эту строку (например, только что сохранённую)
  const reload = reloadOnRevision(['rates', 'currencies'], load)

  async function load(preferId?: string): Promise<void> {
    const request = toListRequest(filter, shell.dateFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await exchangeRateService.listExchangeRates(request)
      if (seq !== loadSeq) return
      rates.value = res.rates
      const want = preferId ?? selectedId.value
      selectedId.value = res.rates.some((r) => r.id === want) ? want : (res.rates[0]?.id ?? '')
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const loadCurrencies = reloadOnRevision('currencies', async (): Promise<void> => {
    try {
      currencies.value = (await databaseService.listDatabaseCurrencies({})).currencies
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // При открытии окна даты фильтра - в пределах года от текущей (пользователь может их очистить или изменить)
  async function init(now: Date = new Date()): Promise<void> {
    Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
    await Promise.all([loadCurrencies(), reload()])
  }

  function select(id: string): void {
    selectedId.value = id
  }

  // Удаляет выбранный курс после подтверждения; нарушения показываются сообщением. Затем выбирается следующая строка, а если её нет - предыдущая
  async function removeSelected(): Promise<void> {
    const rate = selected.value
    if (!rate) return
    const index = rates.value.findIndex((r) => r.id === rate.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('dialog.rate_delete.title'),
      t('dialog.rate_delete.text', {rate: row?.rate || row?.dateTime || rate.id}),
      t('dialog.delete'),
    )
    if (!ok) return
    let violations: Violation[]
    try {
      violations = (await exchangeRateService.deleteExchangeRate({id: rate.id})).violations
    } catch (err) {
      dialogs.showError(err)
      return
    }
    // Нарушения показываются сообщением, строка остается в списке
    if (violations.length > 0) {
      const {language} = useI18n()
      const text = (v: Violation): string => {
        const s = translate(language.value, v.key, v.params)
        return s === v.key ? v.message : s
      }
      dialogs.showMessage(t('dialog.rate_delete.error_title'), violations.map(text).join('\n'))
      return
    }
    bumpRevision('rates')
    const neighbour = rates.value[index + 1] ?? rates.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректной дате в фильтре
    rates.value = rates.value.filter((r) => r.id !== rate.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id ?? '')
  }

  // Перемещение выбора по строкам; без выбора начинает с первой/последней
  function move(step: number): void {
    if (rates.value.length === 0) return
    const index = rates.value.findIndex((r) => r.id === selectedId.value)
    const next = index < 0 ? (step > 0 ? 0 : rates.value.length - 1) : Math.min(Math.max(index + step, 0), rates.value.length - 1)
    selectedId.value = rates.value[next]?.id ?? ''
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, rates, rows, currencies, selectedId, selected, loading,
    dateFromInvalid, dateToInvalid, init, reload, loadCurrencies, select, move, removeSelected,
  }
}
