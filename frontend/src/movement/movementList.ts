import {computed, onScopeDispose, reactive, ref, watch} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountMovement} from '@/api/gen/account_movement'
import type {Violation} from '@/api/gen/common'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountMovementService, accountService} from '@/api/rpc'
import {useViolationContext, type ViolationsView} from '@/batches/batchesList'
import {violationText} from '@/batches/violationText'
import {reloadOnRevision} from '@/catalog/revisions'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {duplicateNote} from '@/docform/duplicate'
import {t, type MessageKey} from '@/i18n'
import {defaultDateRange} from '@/rates/defaultRange'
import {isBoundValid} from '@/rates/filter'
import {useShell} from '@/shell/store'
import {resetTabPosition, useTabPosition} from '@/tabs/position'
import {EMPTY_MOVEMENT_FILTER, type MovementFilter, toMovementRequest} from './filter'
import {movementRows} from './rows'
import {reformatFilterDatesOnFormatChange} from '@/docform/filterDates'

// Пауза после правки фильтра перед повторным запросом
export const MOVEMENT_FILTER_DEBOUNCE_MS = 250

// Образец для «Дублировать»: документ и примечание копии; диалог создания заполняется ими, сохраняет пользователь
export interface MovementCopy {
  doc: AccountMovement
  note: string
}

// Фильтр живет вместе с приложением и сбрасывается при смене БД
const filter = reactive<MovementFilter>({...EMPTY_MOVEMENT_FILTER})
let rangeSet = false

export function resetMovementFilter(): void {
  resetTabPosition('account_movement')
  Object.assign(filter, EMPTY_MOVEMENT_FILTER)
  rangeSet = false
}

watch(useShell().dbPath, resetMovementFilter)
// Даты фильтра следуют за форматом даты и времени БД
reformatFilterDatesOnFormatChange(filter)

// Состояние вкладки «Движение по счету»: фильтр, список с сервера, выбор, действия над выбранным документом
export function useMovementList() {
  const shell = useShell()
  const dialogs = useDialogs()

  const docs = ref<AccountMovement[]>([])
  const accounts = ref<Account[]>([])
  const selectedId = ref('')
  const wantedId = useTabPosition('account_movement', selectedId)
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

  const rows = computed(() => movementRows(docs.value, {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}))
  const selected = computed(() => docs.value.find((x) => x.id === selectedId.value))
  const violationContext = useViolationContext(() => accounts.value)

  // Варианты выбора счета в фильтре: как у счета шапки (без виртуальных и торговых)
  const accountChoices = computed<PickerOption[]>(() => accountFieldOptions(accounts.value, shell.codeSeparator.value))

  // Загружает документы по текущему фильтру; при некорректной дате список не меняется.
  // Выбор сохраняется, если строка осталась в списке; preferId - выбрать этот документ
  async function reload(preferId?: string): Promise<void> {
    const request = toMovementRequest(filter, shell.dateFormat.value, shell.timeFormat.value)
    if (!request) return
    const seq = ++loadSeq
    loadedKey = JSON.stringify(filter)
    loading.value = true
    try {
      const res = await accountMovementService.listAccountMovements(request)
      if (seq !== loadSeq) return
      docs.value = res.account_movements
      loaded.value = true
      const want = preferId ?? wantedId()
      selectedId.value = res.account_movements.some((x) => x.id === want) ? want : ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  // Справочник счетов фильтра перечитывается отдельно (после окон справочников)
  const loadReferences = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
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

  // Удаляет выбранный неразнесенный документ после подтверждения; затем выбирается следующий, иначе предыдущий
  async function removeSelected(): Promise<void> {
    const d = selected.value
    if (!d || d.posted) return
    const index = docs.value.findIndex((x) => x.id === d.id)
    const row = rows.value[index]
    const ok = await dialogs.askConfirm(
      t('account_movement.delete.title'),
      t('account_movement.delete.text', {id: d.id, date: shell.formatDateTime(d.date_time), account: row?.account ?? ''}),
      t('dialog.delete'),
    )
    if (!ok) return
    try {
      const res = await accountMovementService.deleteAccountMovement({id: d.id})
      if (res.violations.length > 0) {
        showViolations('account_movement.delete.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    const neighbour = docs.value[index + 1] ?? docs.value[index - 1]
    // Строка убирается сразу: перезагрузка может не состояться при некорректном фильтре
    docs.value = docs.value.filter((x) => x.id !== d.id)
    selectedId.value = neighbour?.id ?? ''
    await reload(neighbour?.id)
  }

  // Разноска/отмена разноски выбранного документа; нарушения показываются в общем диалоге, выбор сохраняется
  async function run(post: boolean): Promise<void> {
    const d = selected.value
    if (!d || d.posted === post) return
    try {
      const res = post ? await accountMovementService.postAccountMovement({id: d.id}) : await accountMovementService.unpostAccountMovement({id: d.id})
      if (res.violations.length > 0) {
        showViolations(post ? 'account_movement.post.violations_title' : 'account_movement.unpost.violations_title', res.violations)
        return
      }
    } catch (err) {
      dialogs.showError(err)
      return
    }
    await reload(d.id)
  }

  // «Дублировать»: образец и примечание копии для диалога создания (новый несохраненный документ с текущим моментом)
  function duplicateSource(): MovementCopy | undefined {
    const d = selected.value
    if (!d) return undefined
    return {doc: d, note: duplicateNote({id: d.id, dateTime: shell.formatDateTime(d.date_time), note: d.note})}
  }

  // Правка фильтра перезапрашивает список с небольшой задержкой
  watch(filter, () => {
    clearTimeout(timer)
    if (JSON.stringify(filter) === loadedKey) return
    timer = setTimeout(() => void reload(), MOVEMENT_FILTER_DEBOUNCE_MS)
  })
  onScopeDispose(() => clearTimeout(timer))

  return {
    filter, docs, rows, accountChoices, selectedId, selected, loading, loaded, violationsView, dateFromInvalid, dateToInvalid,
    init, reload, refresh: reload, loadReferences, select, onKey, removeSelected, duplicateSource,
    post: () => run(true),
    unpost: () => run(false),
    closeViolations: (): void => {
      violationsView.value = null
    },
  }
}
