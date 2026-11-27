import {computed, ref} from 'vue'
import type {Currency, Violation} from '@/api/gen/common'
import type {CurrencyRow} from '@/api/gen/currency'
import {currencyService} from '@/api/rpc'
import {textMatches} from '@/catalog/filter'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {t, translate, useI18n} from '@/i18n'
import {fractionDigits} from '@/rates/amount'

// Строка таблицы валют: значения готовы к показу
export interface CurrencyTableRow {
  id: string
  symbol: string
  name: string
  // Точность: число знаков дроби и исходный denom, например "2 (100)"
  precision: string
  used: boolean
}

/** Валюта БД -> строка таблицы. */
export function toRow(row: CurrencyRow): CurrencyTableRow {
  const c = row.currency
  const denom = c?.denom ?? 1
  return {
    id: c?.id ?? '',
    symbol: c?.symbol ?? '',
    name: c?.name ?? '',
    precision: `${fractionDigits(denom)} (${denom})`,
    used: row.used,
  }
}

// Состояние окна валют: список с сервера (в порядке ответа), выбранная строка, удаление
export function useCurrencyList() {
  const dialogs = useDialogs()
  const {language} = useI18n()

  const items = ref<CurrencyRow[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  let loadSeq = 0

  const idOf = (r: CurrencyRow): string => r.currency?.id ?? ''
  // Текст фильтра: непустой - показываются валюты, у которых код, символ или название содержат его
  const filterText = ref('')
  const visible = computed(() => items.value.filter((r) => textMatches(filterText.value, r.currency?.id, r.currency?.symbol, r.currency?.name)))
  const rows = computed(() => visible.value.map(toRow))
  const selectedRow = computed(() => visible.value.find((r) => idOf(r) === selectedId.value))
  const selected = computed<Currency | undefined>(() => selectedRow.value?.currency)

  // Загружает список; выбор сохраняется, если строка осталась, иначе выбирается первая; preferId - выбрать эту строку
  const reload = reloadOnRevision('currencies', load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const res = await currencyService.listCurrencyRows({})
      if (seq !== loadSeq) return
      items.value = res.currencies
      const want = preferId ?? selectedId.value
      selectedId.value = visible.value.some((r) => idOf(r) === want) ? want : idOf(visible.value[0] ?? {currency: undefined, used: false})
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  function select(id: string): void {
    selectedId.value = id
  }

  // Перемещение выбора по строкам; без выбора начинает с первой/последней
  function move(step: number): void {
    const list = visible.value
    if (list.length === 0) return
    const index = list.findIndex((r) => idOf(r) === selectedId.value)
    const next = index < 0 ? (step > 0 ? 0 : list.length - 1) : Math.min(Math.max(index + step, 0), list.length - 1)
    selectedId.value = idOf(list[next]!)
  }

  // При смене фильтра выбирается первая подходящая валюта, если выбранная скрыта
  function selectFirstMatch(): void {
    if (visible.value.some((r) => idOf(r) === selectedId.value)) return
    selectedId.value = visible.value[0] ? idOf(visible.value[0]) : ''
  }

  const violationText = (v: Violation): string => {
    const text = translate(language.value, v.key, v.params)
    return text === v.key ? v.message : text
  }

  // Удаляет выбранную валюту после подтверждения; затем выбирается следующая строка, а если её нет - предыдущая.
  // Нарушения (валюта используется) показываются сообщением, список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const currency = selected.value
    if (!currency) return
    const index = visible.value.findIndex((r) => idOf(r) === currency.id)
    const ok = await dialogs.askConfirm(
      t('dialog.currency_delete.title'),
      `${t('dialog.currency_delete.text', {currency: [currency.id, currency.name].filter(Boolean).join(' ')})}\n\n${t('dialog.currency_delete.cascade')}`,
      t('dialog.delete'),
    )
    if (!ok) return
    let violations: Violation[]
    try {
      violations = (await currencyService.deleteCurrency({id: currency.id})).violations
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (violations.length > 0) {
      dialogs.showMessage(t('dialog.currency_delete.error_title'), violations.map(violationText).join('\n'))
      await reload()
      return
    }
    bumpRevision('currencies')
    const neighbour = visible.value[index + 1] ?? visible.value[index - 1]
    await reload(neighbour ? idOf(neighbour) : '')
  }

  return {items, rows, filterText, selectFirstMatch, selectedId, selected, selectedRow, loading, init: reload, reload, select, move, removeSelected}
}
