import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Batch, Operation} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {AnalyticSet} from '@/api/gen/analytic'
import {accountService, batchService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {ANALYTIC_SET_REVISIONS, analyticSetOptions, findAnalyticSet, listAllAnalyticSets} from '@/analytics/setOptions'
import {useDialogs} from '@/dialogs/store'
import {batchDuplicateInput, duplicateNote, runDuplicate} from '@/docform/duplicate'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey, useI18n} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {createParamsSaver, loadReportParams} from '@/reports/reportParams'
import {useShell} from '@/shell/store'
import {accountOptions, findByCode} from './accounts'
import {useBatchCollapse} from './collapse'
import {type BatchFilter, EMPTY_BATCH_FILTER, toBatchRequest} from './filter'
import {applyBatchFilterCodes, BATCH_FILTER_PARAMS, toBatchFilterCodes} from './filterParams'
import {batchKey, batchRows, type TreeRow} from './rows'
import {violationText, type ViolationContext} from './violationText'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const BATCH_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением, сохраняется в БД (report_params) и при смене БД заполняется заново
const emptyFilter = (): BatchFilter => ({...EMPTY_BATCH_FILTER, operationIds: []})
const filter = reactive<BatchFilter>(emptyFilter())
// Фильтр заполнен (по умолчанию, затем сохраненным) для открытой БД; поколение отличает загрузку до смены БД
let filterLoaded = false
let generation = 0
const saver = createParamsSaver(BATCH_FILTER_PARAMS, (err) => useDialogs().showError(err))

export function resetBatchFilter(): void {
  saver.reset()
  Object.assign(filter, emptyFilter())
  filterLoaded = false
  generation++
}

watch(useShell().dbPath, resetBatchFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Нарушения, показываемые в диалоге после проведения или снятия проведения из списка
export interface ViolationsView {
  title: MessageKey
  lines: string[]
}

// Контекст перевода нарушений: валюты берутся из списка счетов
export function useViolationContext(accounts: () => readonly Account[]): () => ViolationContext {
  const shell = useShell()
  const {language} = useI18n()
  return () => ({
    language: language.value,
    decimalSeparator: shell.decimalSeparator.value,
    denomOf: (id) => accounts().find((a) => a.currency?.id === id)?.currency?.denom,
    dateTime: shell.formatDateTime,
    codeSeparator: shell.codeSeparator.value,
  })
}

// Состояние вкладки проводок: фильтр, дерево операций с сервера, выбор, действия над выбранной операцией
export function useBatchesList() {
  const shell = useShell()
  const dialogs = useDialogs()
  const {collapsed, isCollapsed, setCollapsed, toggle} = useBatchCollapse()

  const batches = ref<Batch[]>([])
  const accounts = ref<Account[]>([])
  const analyticSets = ref<AnalyticSet[]>([])
  const operations = ref<Operation[]>([])
  const selectedKey = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  const violationsView = ref<ViolationsView | null>(null)
  let loadSeq = 0
  // Фильтр, по которому список запрошен последним: правка, не меняющая его, повторного запроса не вызывает
  let loadedKey = ''
  let timer: ReturnType<typeof setTimeout> | undefined

  const options = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  const filterAccount = computed(() => findByCode(options.value, filter.account))
  const accountInvalid = computed(() => filter.account.trim() !== '' && !filterAccount.value)
  const analyticSetOpts = computed(() => analyticSetOptions(analyticSets.value, shell.codeSeparator.value))
  const filterAnalyticSet = computed(() => findAnalyticSet(analyticSetOpts.value, filter.analyticSet))
  const analyticSetInvalid = computed(() => filter.analyticSet.trim() !== '' && !filterAnalyticSet.value)
  const invalidDate = (text: string): boolean => text.trim() !== '' && !isBoundValid(text, shell.dateFormat.value, shell.timeFormat.value)
  const dateFromInvalid = computed(() => invalidDate(filter.dateFrom))
  const dateToInvalid = computed(() => invalidDate(filter.dateTo))

  const rows = computed<TreeRow[]>(() =>
    batchRows(batches.value, collapsed.value, {
      decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime,
    }))
  const selectedRow = computed(() => rows.value.find((r) => r.key === selectedKey.value))
  const selected = computed(() => batches.value.find((b) => b.id === selectedRow.value?.batchId))
  const violationContext = useViolationContext(() => accounts.value)

  // Загружает операции по текущему фильтру; при некорректной дате или счете список не меняется.
  // Выбор сохраняется, если строка осталась видимой; preferId - выбрать заголовок этой операции
  async function reload(preferId?: string): Promise<void> {
    const request = toBatchRequest(filter, shell.dateFormat.value, filterAccount.value?.id ?? '0', filterAnalyticSet.value?.id ?? '0', shell.timeFormat.value)
    if (!request || accountInvalid.value || analyticSetInvalid.value) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await batchService.listBatches(request)
      if (seq !== loadSeq) return
      const keep = selectedKey.value
      batches.value = res.batches
      loaded.value = true
      const want = preferId !== undefined ? batchKey(preferId) : keep
      const visible = (key: string): boolean => rows.value.some((r) => r.key === key)
      if (visible(want)) selectedKey.value = want
      else if (visible(batchKey(selectedRowBatchId(want)))) selectedKey.value = batchKey(selectedRowBatchId(want))
      else selectedKey.value = ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Ключ строки проводки "l<batch>-<line>" -> id операции
  const selectedRowBatchId = (key: string): string => /^l(\d+)-/.exec(key)?.[1] ?? key.replace(/^b/, '')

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

  // Счета и операции перечитываются целиком (вкладка активирована, закрыты окна курсов, валют, редактор)
  async function refresh(preferId?: string): Promise<void> {
    await Promise.all([loadAccounts(), loadAnalyticSets(), reload(preferId)])
  }

  // Коды фильтра для сохранения; undefined - введенное не читается (не сохраняется)
  const filterCodes = () => toBatchFilterCodes(filter, shell.dateFormat.value, shell.timeFormat.value,
    filter.account.trim() === '' ? '' : filterAccount.value?.id, filter.analyticSet.trim() === '' ? '' : filterAnalyticSet.value?.id)

  // При первом открытии в БД даты фильтра - в пределах года от текущей, поверх - сохраненный фильтр
  async function init(now: Date = new Date()): Promise<void> {
    const gen = generation
    const readSaved = async (): Promise<Record<string, unknown>> => {
      if (filterLoaded) return {}
      try {
        return await loadReportParams(BATCH_FILTER_PARAMS)
      } catch (err) {
        dialogs.showError(err)
        return {}
      }
    }
    // загрузка счетов и наборов аналитик нужна до запроса: по ним определяются id фильтра
    const [saved] = await Promise.all([readSaved(), loadAccounts(), loadAnalyticSets(), loadOperations()])
    if (gen !== generation) return
    if (!filterLoaded) {
      Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
      applyBatchFilterCodes(filter, saved, shell.dateFormat.value, shell.timeFormat.value,
        (id) => options.value.find((o) => o.id === id)?.code, (id) => analyticSetOpts.value.find((o) => o.id === id)?.code)
      const codes = filterCodes()
      if (codes) saver.remember(codes)
      filterLoaded = true
    }
    await reload()
  }

  // Типы операций для фильтра
  async function loadOperations(): Promise<void> {
    try {
      operations.value = (await batchService.listOperations({})).operations
    } catch (err) {
      dialogs.showError(err)
    }
  }

  // Выбирает операцию id по запросу из другой вкладки. Если текущий фильтр скрывает ее, фильтр сбрасывается целиком
  // (даты тоже: операция может быть вне диапазона) и список перечитывается
  async function focusBatch(id: string): Promise<void> {
    await reload(id)
    if (selectedKey.value === batchKey(id)) return
    Object.assign(filter, emptyFilter())
    await reload(id)
  }

  const select = (key: string): void => {
    selectedKey.value = key
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((r) => r.key === selectedKey.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedKey.value = rows.value[next]!.key
  }

  function toggleSelected(): void {
    const row = selectedRow.value
    if (row?.kind === 'batch' && row.expandable) toggle(row.batchId)
  }

  // Влево: свернуть развернутую операцию, иначе перейти к заголовку операции
  function collapseOrParent(): void {
    const row = selectedRow.value
    if (!row) return
    if (row.kind === 'batch') {
      if (row.expandable && !row.collapsed) setCollapsed(row.batchId, true)
    } else {
      selectedKey.value = batchKey(row.batchId)
    }
  }

  function expand(): void {
    const row = selectedRow.value
    if (row?.kind === 'batch' && row.expandable) setCollapsed(row.batchId, false)
  }

  // Возвращает true, если клавиша обработана (Enter открывает операцию - это делает компонент)
  function onKey(key: string): boolean {
    switch (key) {
      case 'ArrowDown': move(1); return true
      case 'ArrowUp': move(-1); return true
      case 'ArrowLeft': collapseOrParent(); return true
      case 'ArrowRight': expand(); return true
      case ' ': toggleSelected(); return true
      default: return false
    }
  }

  // Удаляет выбранную непроведенную операцию после подтверждения; затем выбирается следующая, иначе предыдущая
  async function removeSelected(): Promise<void> {
    const batch = selected.value
    if (!batch || batch.posted || batch.is_auto) return
    const index = batches.value.findIndex((b) => b.id === batch.id)
    const ok = await dialogs.askConfirm(
      t('batches.delete.title'),
      t('batches.delete.text', {date: shell.formatDateTime(batch.date_time), operation: batch.operation?.label ?? ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await batchService.deleteBatch({id: batch.id})
      if (res.violations.length > 0) {
        showViolations('batches.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = batches.value[index + 1] ?? batches.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректном фильтре
    batches.value = batches.value.filter((b) => b.id !== batch.id)
    selectedKey.value = neighbour ? batchKey(neighbour.id) : ''
    await reload(neighbour?.id)
  }

  // Проведение/снятие проведения выбранной операции без открытия редактора
  async function run(post: boolean): Promise<void> {
    const batch = selected.value
    // автоматические операции управляются из исходной бизнес-операции
    if (!batch || batch.is_auto || batch.posted === post) return
    try {
      const res = post ? await batchService.postBatch({id: batch.id}) : await batchService.unpostBatch({id: batch.id})
      if (res.violations.length > 0) {
        const ctx = violationContext()
        violationsView.value = {
          title: post ? 'batches.violations.title' : 'batches.unpost.title',
          lines: res.violations.map((v) => violationText(v, ctx)),
        }
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(batch.id)
  }

  function showViolations(title: MessageKey, vs: readonly Violation[]): void {
    violationsView.value = {title, lines: vs.map((v) => violationText(v, violationContext()))}
  }

  // Дублирование выбранного документа: новый неразнесенный документ с текущим моментом; после создания он выбирается в списке
  async function duplicateSelected(): Promise<void> {
    const b = selected.value
    if (!b) return
    const note = duplicateNote({id: b.id, dateTime: shell.formatDateTime(b.date_time), note: b.notes, type: b.operation?.label ?? ''})
    await runDuplicate(async () => {
      const res = await batchService.saveBatch(batchDuplicateInput(b, note))
      return {id: res.batch?.id, violations: res.violations}
    }, {showViolations, showError: (err) => dialogs.showError(err), reload: (id) => reload(id)})
  }

  // Правка фильтра сохраняется и перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    const codes = filterLoaded ? filterCodes() : undefined
    if (codes) saver.schedule(codes)
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), BATCH_FILTER_DEBOUNCE_MS)
  })
  // Закрытие вкладки сохраняет отложенную правку фильтра, если БД та же
  const openedDb = shell.dbPath.value
  onScopeDispose(() => {
    clearTimeout(timer)
    if (shell.dbPath.value === openedDb) saver.flush()
  })

  return {
    filter, batches, accounts, analyticSets, operations, options, analyticSetOpts, rows, selectedKey, selectedRow, selected, loading, loaded, violationsView,
    dateFromInvalid, dateToInvalid, accountInvalid, analyticSetInvalid, isCollapsed, toggle,
    init, reload, refresh, focusBatch, loadAccounts, loadAnalyticSets, select, onKey, removeSelected, duplicateSelected,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
