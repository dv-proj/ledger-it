import {computed, ref} from 'vue'
import type {RecountAccountBalancesResponse, RecountItemStocksResponse} from '@/api/gen/recount'
import {recountService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'

// Какие пересчеты отмечены при открытии окна (команда меню отмечает свой пересчет)
export interface RecountPreset {
  balances: boolean
  stocks: boolean
}

// Итог запуска: режим и ответы выбранных пересчетов (null - пересчет не запускался)
export interface RecountResult {
  fix: boolean
  balances: RecountAccountBalancesResponse | null
  stocks: RecountItemStocksResponse | null
}

/**
 * Состояние окна «Пересчет остатков»: выбор пересчетов (остатки счетов, остатки ТМЦ), режим (проверка или исправление) и итог.
 * Сверку и исправление выполняет backend; перед исправлением запрашивается подтверждение, ошибки показывает общее окно ошибки.
 */
export function useRecountForm(preset: RecountPreset) {
  const dialogs = useDialogs()
  const {t} = useI18n()

  const balances = ref(preset.balances)
  const stocks = ref(preset.stocks)
  const fix = ref(false)
  const result = ref<RecountResult | null>(null)
  const busy = ref(false)

  const canRun = computed(() => !busy.value && (balances.value || stocks.value))

  // Запускает выбранные пересчеты по очереди; ошибка прерывает запуск, уже полученный итог остается в окне
  async function run(): Promise<void> {
    if (!canRun.value) return
    if (fix.value && !(await dialogs.askConfirm(t('recount.confirm.title'), t('recount.confirm.text'), t('recount.confirm.run')))) return
    busy.value = true
    const res: RecountResult = {fix: fix.value, balances: null, stocks: null}
    result.value = null
    try {
      if (balances.value) res.balances = await recountService.recountAccountBalances({fix: res.fix})
      if (stocks.value) res.stocks = await recountService.recountItemStocks({fix: res.fix})
    } catch (err) {
      dialogs.showError(err)
    } finally {
      busy.value = false
      if (res.balances || res.stocks) result.value = res
    }
  }

  return {balances, stocks, fix, result, busy, canRun, run}
}
