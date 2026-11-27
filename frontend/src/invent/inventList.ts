import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Violation} from '@/api/gen/common'
import type {InventJournal, InventOperation} from '@/api/gen/invent'
import {inventService} from '@/api/rpc'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {useDialogs} from '@/dialogs/store'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {useShell} from '@/shell/store'
import {duplicateNote, inventDuplicateInput, runDuplicate} from '@/docform/duplicate'
import {EMPTY_INVENT_FILTER, type InventFilter, toInventRequest} from './filter'
import {useInventCollapse} from './collapse'
import {inventRows, inventTreeRows} from './rows'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const INVENT_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const emptyFilter = (): InventFilter => ({...EMPTY_INVENT_FILTER, operationIds: []})
const filter = reactive<InventFilter>(emptyFilter())
let rangeSet = false

export function resetInventFilter(): void {
  Object.assign(filter, emptyFilter())
  rangeSet = false
}

watch(useShell().dbPath, resetInventFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Состояние вкладки журналов: фильтр, список с сервера, выбор, действия над выбранным журналом
export function useInventList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const collapse = useInventCollapse()
  const journals = ref<InventJournal[]>([])
  const operations = ref<InventOperation[]>([])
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

  const rows = computed(() =>
    inventRows(journals.value, {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}))
  const treeRows = computed(() =>
    inventTreeRows(journals.value, collapse.collapsed.value, {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}))
  const selected = computed(() => journals.value.find((j) => j.id === selectedId.value))
  const violationContext = useViolationContext(() => [])

  // Загружает журналы по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать этот журнал
  async function reload(preferId?: string): Promise<void> {
    const request = toInventRequest(filter, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await inventService.listInventJournals(request)
      if (seq !== loadSeq) return
      journals.value = res.journals
      loaded.value = true
      const want = preferId ?? selectedId.value
      selectedId.value = res.journals.some((j) => j.id === want) ? want : ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // При первом открытии даты фильтра - в пределах года от текущей (пользователь может их очистить или изменить)
  async function init(now: Date = new Date()): Promise<void> {
    if (!rangeSet) {
      Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
      rangeSet = true
    }
    await Promise.all([reload(), loadOperations()])
  }

  // Типы документов для фильтра
  async function loadOperations(): Promise<void> {
    try {
      operations.value = (await inventService.listInventOperations({})).operations
    } catch (err) {
      dialogs.showError(err)
    }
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

  // Влево сворачивает развернутый журнал, вправо разворачивает свернутый
  function collapseSelected(value: boolean): void {
    const j = selected.value
    if (j && j.lines.length > 0) collapse.setCollapsed(j.id, value)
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

  // Удаляет выбранный неразнесенный журнал после подтверждения; затем выбирается следующий, иначе предыдущий
  async function removeSelected(): Promise<void> {
    const j = selected.value
    if (!j || j.posted) return
    const index = journals.value.findIndex((x) => x.id === j.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('invent.delete.title'),
      t('invent.delete.text', {date: shell.formatDateTime(j.date_time), journal: row ? [row.operation, row.counterparty, row.amount].filter(Boolean).join(' ') : ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await inventService.deleteInventJournal({id: j.id})
      if (res.violations.length > 0) {
        showViolations('invent.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = journals.value[index + 1] ?? journals.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректном фильтре
    journals.value = journals.value.filter((x) => x.id !== j.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
  }

  // Разноска/отмена разноски выбранного журнала; нарушения показываются в общем диалоге, выбор сохраняется
  async function run(post: boolean): Promise<void> {
    const j = selected.value
    if (!j || j.posted === post) return
    try {
      const res = post ? await inventService.postInventJournal({id: j.id}) : await inventService.unpostInventJournal({id: j.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'invent.post.violations_title' : 'invent.unpost.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(j.id)
  }

  // Дублирование выбранного документа: новый неразнесенный документ с текущим моментом; после создания он выбирается в списке
  async function duplicateSelected(): Promise<void> {
    const j = selected.value
    if (!j) return
    const note = duplicateNote({id: j.id, dateTime: shell.formatDateTime(j.date_time), note: j.note})
    await runDuplicate(async () => {
      const res = await inventService.createInventJournal(inventDuplicateInput(j, note))
      return {id: res.journal?.id, violations: res.violations}
    }, {showViolations, showError: (err) => dialogs.showError(err), reload: (id) => reload(id)})
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), INVENT_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, journals, rows, treeRows, operations, isCollapsed: collapse.isCollapsed, toggle: collapse.toggle, selectedId, selected, loading, loaded, violationsView, dateFromInvalid, dateToInvalid,
    init, reload, refresh: reload, select, onKey, removeSelected, duplicateSelected,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
