import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Batch, Operation} from '@/api/gen/batch'
import type {Violation} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import {accountService, batchService, counterpartyService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {counterpartyOptions, findCounterparty} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {batchDuplicateInput, duplicateNote, runDuplicate} from '@/docform/duplicate'
import {isBoundValid} from '@/rates/filter'
import {t, type MessageKey, useI18n} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {useShell} from '@/shell/store'
import {accountOptions, findByCode} from './accounts'
import {useBatchCollapse} from './collapse'
import {type BatchFilter, EMPTY_BATCH_FILTER, toBatchRequest} from './filter'
import {batchKey, batchRows, type TreeRow} from './rows'
import {violationText, type ViolationContext} from './violationText'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const BATCH_FILTER_DEBOUNCE_MS = 250

// Фильтр живет вместе с приложением (как состояние свертывания) и сбрасывается при смене БД
const emptyFilter = (): BatchFilter => ({...EMPTY_BATCH_FILTER, operationIds: []})
const filter = reactive<BatchFilter>(emptyFilter())
let rangeSet = false

export function resetBatchFilter(): void {
  Object.assign(filter, emptyFilter())
  rangeSet = false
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
  const counterparties = ref<Counterparty[]>([])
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
  const counterpartyOpts = computed(() => counterpartyOptions(counterparties.value, shell.codeSeparator.value))
  const filterCounterparty = computed(() => findCounterparty(counterpartyOpts.value, filter.counterparty))
  const counterpartyInvalid = computed(() => filter.counterparty.trim() !== '' && !filterCounterparty.value)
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
    const request = toBatchRequest(filter, shell.dateFormat.value, filterAccount.value?.id ?? '0', filterCounterparty.value?.id ?? '0', shell.timeFormat.value)
    if (!request || accountInvalid.value || counterpartyInvalid.value) return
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

  const loadCounterparties = reloadOnRevision('counterparties', async (): Promise<void> => {
    try {
      counterparties.value = (await counterpartyService.listCounterparties({})).counterparties
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Счета и операции перечитываются целиком (вкладка активирована, закрыты окна курсов, валют, редактор)
  async function refresh(preferId?: string): Promise<void> {
    await Promise.all([loadAccounts(), loadCounterparties(), reload(preferId)])
  }

  // При первом открытии даты фильтра - в пределах года от текущей (пользователь может их очистить или изменить)
  async function init(now: Date = new Date()): Promise<void> {
    if (!rangeSet) {
      Object.assign(filter, defaultDateRange(now, shell.dateFormat.value))
      rangeSet = true
    }
    // загрузка счетов и контрагентов нужна до запроса: по ним определяются id фильтра
    await Promise.all([loadAccounts(), loadCounterparties(), loadOperations()])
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
    rangeSet = true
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

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), BATCH_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, batches, accounts, counterparties, operations, options, counterpartyOpts, rows, selectedKey, selectedRow, selected, loading, loaded, violationsView,
    dateFromInvalid, dateToInvalid, accountInvalid, counterpartyInvalid, isCollapsed, toggle,
    init, reload, refresh, focusBatch, loadAccounts, loadCounterparties, select, onKey, removeSelected, duplicateSelected,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
