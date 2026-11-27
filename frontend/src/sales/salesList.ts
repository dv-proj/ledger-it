import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Location} from '@/api/gen/location'
import type {SalesTable} from '@/api/gen/sales'
import {counterpartyService, locationService, salesService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {counterpartyOptions} from '@/counterparties/options'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {duplicateNote, runDuplicate, salesDuplicateInput} from '@/docform/duplicate'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {useShell} from '@/shell/store'
import {useSalesCollapse} from './collapse'
import {EMPTY_SALES_FILTER, type SalesFilter, toSalesRequest} from './filter'
import {salesRows, salesTreeRows} from './rows'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const SALES_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const filter = reactive<SalesFilter>({...EMPTY_SALES_FILTER})
let rangeSet = false

export function resetSalesFilter(): void {
  Object.assign(filter, EMPTY_SALES_FILTER)
  rangeSet = false
}

watch(useShell().dbPath, resetSalesFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Состояние вкладки продаж: фильтр, список с сервера, выбор, действия над выбранной продажей
export function useSalesList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const collapse = useSalesCollapse()
  const tables = ref<SalesTable[]>([])
  const counterparties = ref<Counterparty[]>([])
  const locations = ref<Location[]>([])
  const selectedId = ref('')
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

  const fmt = () => ({decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime})
  const rows = computed(() => salesRows(tables.value, fmt()))
  const treeRows = computed(() => salesTreeRows(tables.value, collapse.collapsed.value, fmt()))
  const selected = computed(() => tables.value.find((x) => x.id === selectedId.value))
  const violationContext = useViolationContext(() => [])

  // Варианты выбора в фильтре
  const counterpartyChoices = computed<PickerOption[]>(() => counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})))
  const locationChoices = computed<PickerOption[]>(() => locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name})))

  // Загружает продажи по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать эту продажу
  async function reload(preferId?: string): Promise<void> {
    const request = toSalesRequest(filter, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await salesService.listSalesTables(request)
      if (seq !== loadSeq) return
      tables.value = res.sales_tables
      loaded.value = true
      const want = preferId ?? selectedId.value
      selectedId.value = res.sales_tables.some((x) => x.id === want) ? want : ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Справочники фильтра перечитываются отдельно (после окон справочников)
  const loadReferences = reloadOnRevision(['counterparties', 'locations'], async (): Promise<void> => {
    try {
      const [c, l] = await Promise.all([counterpartyService.listCounterparties({}), locationService.listLocations({})])
      counterparties.value = c.counterparties
      locations.value = l.locations
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // При первом открытии даты фильтра - в пределах года от текущей (пользователь может их очистить или изменить)
  async function init(now: Date = new Date()): Promise<void> {
    if (!rangeSet) {
      Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
      rangeSet = true
    }
    await Promise.all([reload(), loadReferences()])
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

  // Влево сворачивает развернутую продажу, вправо разворачивает свернутую
  function collapseSelected(value: boolean): void {
    const p = selected.value
    if (p && p.lines.length > 0) collapse.setCollapsed(p.id, value)
  }

  // Возвращает true, если клавиша обработана (Enter открывает редактор - это делает компонент)
  function onKey(key: string): boolean {
    if (key === 'ArrowLeft') collapseSelected(true)
    else if (key === 'ArrowRight') collapseSelected(false)
    else if (key === 'ArrowDown') move(1)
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

  // Удаляет выбранную неразнесенную продажу после подтверждения; затем выбирается следующая, иначе предыдущая
  async function removeSelected(): Promise<void> {
    const p = selected.value
    if (!p || p.posted) return
    const index = tables.value.findIndex((x) => x.id === p.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('sales.delete.title'),
      t('sales.delete.text', {date: shell.formatDateTime(p.date_time), sales: row ? [row.counterparty, row.amount].filter(Boolean).join(' ') : ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await salesService.deleteSalesTable({id: p.id})
      if (res.violations.length > 0) {
        showViolations('sales.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = tables.value[index + 1] ?? tables.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректном фильтре
    tables.value = tables.value.filter((x) => x.id !== p.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
  }

  // Разноска/отмена разноски выбранной продажи; нарушения показываются в общем диалоге, выбор сохраняется
  async function run(post: boolean): Promise<void> {
    const p = selected.value
    if (!p || p.posted === post) return
    try {
      const res = post ? await salesService.postSalesTable({id: p.id}) : await salesService.unpostSalesTable({id: p.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'sales.post.violations_title' : 'sales.unpost.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(p.id)
  }

  // Дублирование выбранного документа: новый неразнесенный документ с текущим моментом; после создания он выбирается в списке
  async function duplicateSelected(): Promise<void> {
    const s = selected.value
    if (!s) return
    const note = duplicateNote({id: s.id, dateTime: shell.formatDateTime(s.date_time), note: s.note})
    await runDuplicate(async () => {
      const res = await salesService.createSalesTable(salesDuplicateInput(s, note))
      return {id: res.sales_table?.id, violations: res.violations}
    }, {showViolations: showViolations, showError: (err) => dialogs.showError(err), reload: (id) => reload(id)})
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), SALES_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, tables, rows, treeRows, counterpartyChoices, locationChoices, isCollapsed: collapse.isCollapsed, toggle: collapse.toggle, selectedId, selected, loading, loaded,
    violationsView, dateFromInvalid, dateToInvalid, init, reload, refresh: reload, loadReferences, select, onKey, removeSelected, duplicateSelected,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
