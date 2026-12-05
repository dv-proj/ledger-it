import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import type {AnalyticSet} from '@/api/gen/analytic'
import type {Exchange} from '@/api/gen/exchange'
import {ANALYTIC_SET_REVISIONS, listAllAnalyticSets} from '@/analytics/setOptions'
import {accountService, exchangeService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {useDialogs} from '@/dialogs/store'
import {duplicateNote, exchangeDuplicateInput, runDuplicate} from '@/docform/duplicate'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {useShell} from '@/shell/store'
import {resetTabPosition, useTabPosition} from '@/tabs/position'
import {EMPTY_EXCHANGE_FILTER, type ExchangeFilter, toExchangeRequest} from './filter'
import {exchangeRows} from './rows'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const EXCHANGE_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const filter = reactive<ExchangeFilter>({...EMPTY_EXCHANGE_FILTER})
let rangeSet = false

export function resetExchangeFilter(): void {
  resetTabPosition('exchanges')
  Object.assign(filter, EMPTY_EXCHANGE_FILTER)
  rangeSet = false
}

watch(useShell().dbPath, resetExchangeFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Состояние вкладки обменов: фильтр дат, список с сервера, выбор, действия над выбранным обменом
export function useExchangesList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const exchanges = ref<Exchange[]>([])
  const accounts = ref<Account[]>([])
  const analyticSets = ref<AnalyticSet[]>([])
  const selectedId = ref('')
  const wantedId = useTabPosition('exchanges', selectedId)
  const loading = ref(false)
  const loaded = ref(false)
  const violationsView = ref<ViolationsView | null>(null)
  let loadSeq = 0
  // Фильтр, по которому список запрошен последним: правка, не меняющая его, повторного запроса не вызывает
  let loadedKey = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(filter.dateFrom))
  const dateToInvalid = computed(() => invalidDate(filter.dateTo))

  const rows = computed(() =>
    exchangeRows(exchanges.value, {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}))
  const selected = computed(() => exchanges.value.find((e) => e.id === selectedId.value))
  const violationContext = useViolationContext(() => accounts.value)

  // Загружает обмены по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать этот обмен
  async function reload(preferId?: string): Promise<void> {
    const request = toExchangeRequest(filter, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await exchangeService.listExchanges(request)
      if (seq !== loadSeq) return
      exchanges.value = res.exchanges
      loaded.value = true
      const want = preferId ?? wantedId()
      selectedId.value = res.exchanges.some((e) => e.id === want) ? want : ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  const loadAnalyticSets = reloadOnRevision(ANALYTIC_SET_REVISIONS, async (): Promise<void> => {
    try {
      analyticSets.value = await listAllAnalyticSets()
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Список и справочники для редактора перечитываются целиком (вкладка активирована, закрыт редактор или окно справочника)
  async function refresh(preferId?: string): Promise<void> {
    await Promise.all([loadAccounts(), loadAnalyticSets(), reload(preferId)])
  }

  // При первом открытии даты фильтра - в пределах года от текущей (пользователь может их очистить или изменить)
  async function init(now: Date = new Date()): Promise<void> {
    if (!rangeSet) {
      Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
      rangeSet = true
    }
    await Promise.all([loadAccounts(), loadAnalyticSets(), reload()])
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((r) => r.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  // Возвращает true, если клавиша обработана (Enter открывает редактор - это делает компонент)
  function onKey(key: string): boolean {
    if (key === 'ArrowDown') move(1)
    else if (key === 'ArrowUp') move(-1)
    else if (key === 'Home') selectedId.value = rows.value[0]?.id ?? ''
    else if (key === 'End') selectedId.value = rows.value[rows.value.length - 1]?.id ?? ''
    else return false
    return true
  }

  function showViolations(title: MessageKey, vs: readonly Violation[]): void {
    const ctx = violationContext()
    violationsView.value = {title, lines: vs.map((v) => violationText(v, ctx))}
  }

  // Удаляет выбранный неразнесенный обмен после подтверждения; затем выбирается следующий, иначе предыдущий
  async function removeSelected(): Promise<void> {
    const ex = selected.value
    if (!ex || ex.posted) return
    const index = exchanges.value.findIndex((e) => e.id === ex.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('exchanges.delete.title'),
      t('exchanges.delete.text', {date: shell.formatDateTime(ex.date_time), exchange: row ? `${row.fromAccount} ${row.fromAmount} → ${row.toAccount} ${row.toAmount}` : ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await exchangeService.deleteExchange({id: ex.id})
      if (res.violations.length > 0) {
        showViolations('exchanges.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = exchanges.value[index + 1] ?? exchanges.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректном фильтре
    exchanges.value = exchanges.value.filter((e) => e.id !== ex.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
  }

  // Разноска/отмена разноски выбранного обмена; нарушения показываются в общем диалоге, выбор сохраняется
  async function run(post: boolean): Promise<void> {
    const ex = selected.value
    if (!ex || ex.posted === post) return
    try {
      const res = post ? await exchangeService.postExchange({id: ex.id}) : await exchangeService.unpostExchange({id: ex.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'exchanges.post.violations_title' : 'exchanges.unpost.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(ex.id)
  }

  // Дублирование выбранного документа: новый неразнесенный документ с текущим моментом; после создания он выбирается в списке
  async function duplicateSelected(): Promise<void> {
    const ex = selected.value
    if (!ex) return
    const note = duplicateNote({id: ex.id, dateTime: shell.formatDateTime(ex.date_time), note: ex.note})
    await runDuplicate(async () => {
      const res = await exchangeService.createExchange(exchangeDuplicateInput(ex, note))
      return {id: res.exchange?.id, violations: res.violations}
    }, {showViolations: showViolations, showError: (err) => dialogs.showError(err), reload: (id) => reload(id)})
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), EXCHANGE_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, exchanges, accounts, analyticSets, rows, selectedId, selected, loading, loaded, violationsView,
    dateFromInvalid, dateToInvalid, init, reload, refresh, loadAccounts, loadAnalyticSets, select, onKey, removeSelected, duplicateSelected,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
