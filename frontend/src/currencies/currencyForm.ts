import {computed, ref} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {CurrencyRow} from '@/api/gen/currency'
import {currencyService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {DENOMS} from '@/dialogs/createDatabaseForm'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'

export type CurrencyFieldName = 'id' | 'symbol' | 'name' | 'denom'

export const CURRENCY_ID_MAX = 10
export const DEFAULT_CURRENCY_DENOM = 100
export {DENOMS}

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, CurrencyFieldName> = {id: 'id', symbol: 'symbol', name: 'name', denom: 'denom'}

/** Ограничение ввода кода валюты: только A-Z и цифры в верхнем регистре, не длиннее CURRENCY_ID_MAX. Допустимость кода проверяет backend. */
export function limitCurrencyId(text: string): string {
  return text.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, CURRENCY_ID_MAX)
}

// Состояние и отправка формы валюты (создание, если row не задан, иначе изменение); без привязки к компоненту
export function useCurrencyForm(row: CurrencyRow | undefined) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const current = row?.currency

  const idValue = ref(current?.id ?? '')
  const symbolValue = ref(current?.symbol ?? '')
  const nameValue = ref(current?.name ?? '')
  const denomValue = ref<number>(current?.denom ?? DEFAULT_CURRENCY_DENOM)
  const busy = ref(false)
  // Стандартный список ISO 4217 (только при создании): выбор кода заполняет остальные поля
  const standard = ref<Currency[]>([])

  // Код и точность используемой валюты менять нельзя (правило backend; здесь только удобство)
  const locked = computed(() => !!row?.used)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const idField = editable(idValue, 'id', limitCurrencyId)
  // Выбор кода из стандартного списка заполняет символ, название и точность; их можно изменить
  const id = computed({
    get: () => idField.value,
    set(value: string) {
      idField.value = value
      if (current) return
      const entry = standard.value.find((c) => c.id === idValue.value)
      if (!entry) return
      symbolValue.value = entry.symbol
      nameValue.value = entry.name
      denomValue.value = entry.denom
    },
  })
  const symbol = editable(symbolValue, 'symbol')
  const name = editable(nameValue, 'name')
  const denom = editable(denomValue, 'denom')

  // Загрузка стандартного списка валют; при ошибке показывается сообщение, ввод вручную остается доступным
  async function loadStandard(): Promise<void> {
    if (current) return
    try {
      standard.value = (await currencyService.listStandardCurrencies({})).currencies
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // Сохранённая валюта или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {id: idValue.value, symbol: symbolValue.value.trim(), name: nameValue.value.trim(), denom: denomValue.value}
      const result = current
        ? await currencyService.updateCurrency({id: current.id, currency: input})
        : await currencyService.createCurrency(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('currencies')
      return result.violations.length > 0 ? undefined : (result.currency?.id ?? input.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {id, standard, loadStandard, symbol, name, denom, locked, busy, errors, generalError, tr, clear, submit}
}
