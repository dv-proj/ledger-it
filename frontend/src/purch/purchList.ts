import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Location} from '@/api/gen/location'
import type {PurchTable} from '@/api/gen/purch'
import {counterpartyService, locationService, purchService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {counterpartyOptions} from '@/counterparties/options'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {duplicateNote, purchDuplicateInput, runDuplicate} from '@/docform/duplicate'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {useShell} from '@/shell/store'
import {usePurchCollapse} from './collapse'
import {EMPTY_PURCH_FILTER, type PurchFilter, toPurchRequest} from './filter'
import {purchRows, purchTreeRows} from './rows'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const PURCH_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const filter = reactive<PurchFilter>({...EMPTY_PURCH_FILTER})
let rangeSet = false

export function resetPurchFilter(): void {
  Object.assign(filter, EMPTY_PURCH_FILTER)
  rangeSet = false
}

watch(useShell().dbPath, resetPurchFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Состояние вкладки закупок: фильтр, список с сервера, выбор, действия над выбранной закупкой
export function usePurchList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const collapse = usePurchCollapse()
  const tables = ref<PurchTable[]>([])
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
  const rows = computed(() => purchRows(tables.value, fmt()))
  const treeRows = computed(() => purchTreeRows(tables.value, collapse.collapsed.value, fmt()))
  const selected = computed(() => tables.value.find((x) => x.id === selectedId.value))
  const violationContext = useViolationContext(() => [])

  // Варианты выбора в фильтре
  const counterpartyChoices = computed<PickerOption[]>(() => counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name})))
  const locationChoices = computed<PickerOption[]>(() => locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name})))

  // Загружает закупки по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать эту закупку
  async function reload(preferId?: string): Promise<void> {
    const request = toPurchRequest(filter, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await purchService.listPurchTables(request)
      if (seq !== loadSeq) return
      tables.value = res.purch_tables
      loaded.value = true
      const want = preferId ?? selectedId.value
      selectedId.value = res.purch_tables.some((x) => x.id === want) ? want : ''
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

  // Влево сворачивает развернутую закупку, вправо разворачивает свернутую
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

  // Удаляет выбранную неразнесенную закупку после подтверждения; затем выбирается следующая, иначе предыдущая
  async function removeSelected(): Promise<void> {
    const p = selected.value
    if (!p || p.posted) return
    const index = tables.value.findIndex((x) => x.id === p.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('purch.delete.title'),
      t('purch.delete.text', {date: shell.formatDateTime(p.date_time), purch: row ? [row.counterparty, row.amount].filter(Boolean).join(' ') : ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await purchService.deletePurchTable({id: p.id})
      if (res.violations.length > 0) {
        showViolations('purch.delete.violations_title', res.violations)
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

  // Разноска/отмена разноски выбранной закупки; нарушения показываются в общем диалоге, выбор сохраняется
  async function run(post: boolean): Promise<void> {
    const p = selected.value
    if (!p || p.posted === post) return
    try {
      const res = post ? await purchService.postPurchTable({id: p.id}) : await purchService.unpostPurchTable({id: p.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'purch.post.violations_title' : 'purch.unpost.violations_title', res.violations)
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
    const p = selected.value
    if (!p) return
    const note = duplicateNote({id: p.id, dateTime: shell.formatDateTime(p.date_time), note: p.note})
    await runDuplicate(async () => {
      const res = await purchService.createPurchTable(purchDuplicateInput(p, note))
      return {id: res.purch_table?.id, violations: res.violations}
    }, {showViolations, showError: (err) => dialogs.showError(err), reload: (id) => reload(id)})
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), PURCH_FILTER_DEBOUNCE_MS)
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
