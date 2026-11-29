<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import BatchViolationsDialog from '@/batches/BatchViolationsDialog.vue'
import GlEntriesButton from '@/batches/GlEntriesButton.vue'
import {useBrowse} from '@/catalog/browse'
import {useCommands} from '@/commands'
import DropdownPanel from '@/components/DropdownPanel.vue'
import NumberFilter from '@/components/NumberFilter.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useSplit, VSPLIT_KEY, VSPLIT_MIN_PANE, VSPLIT_TABLE} from '@/items/useSplit'
import {NUMBER_COLUMN} from '@/table/docColumns'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useContractList} from './contractList'
import {LOAN_KIND, VENDOR_KIND} from './amend'
import AmendEditDialog from './AmendEditDialog.vue'
import ContractEditDialog from './ContractEditDialog.vue'
import DepositOperationEditDialog from './DepositOperationEditDialog.vue'
import {useKindOperations} from './kindOperations'
import {enumLabel} from './labels'
import {useOperationsList} from './operationsList'
import {
  AMEND_OPERATION, DELIVERY_OPERATION, isAmountOperation, isVendorPaymentOperation, LOAN_PAYMENT_OPERATION, OTHER_PAYMENT_OPERATION, PAYOUT_OPERATION,
} from './operationRows'
import LoanPaymentEditDialog from './LoanPaymentEditDialog.vue'
import LoanPaymentsDialog from './LoanPaymentsDialog.vue'
import OtherPaymentEditDialog from './OtherPaymentEditDialog.vue'
import PayoutEditDialog from './PayoutEditDialog.vue'
import type {OperationCopy} from './operationForm'
import RemindDraftsDialog from './RemindDraftsDialog.vue'
import {draftsSample} from './remindDraftsForm'
import StateOperationEditDialog from './StateOperationEditDialog.vue'
import type {StateOperationId} from './stateOperationForm'
import {contractNewRequest} from './newRequest'
import VendorDeliveryEditDialog from './VendorDeliveryEditDialog.vue'
import VendorPaymentEditDialog from './VendorPaymentEditDialog.vue'

// Вкладка договоров: одна вкладка из двух частей с перетаскиваемым разделителем - сверху список договоров, снизу операции выбранного договора
const {t} = useI18n()
const dialogs = useDialogs()
const list = useContractList()
const {filter, rows, selectedId, selected, violationsView} = list
// Операции следуют за выбранным договором; после проведения/отмены/удаления состояние договора в верхнем списке перечитывается
const ops = useOperationsList(() => selected.value, () => void list.refresh())
const {selectedId: opSelectedId, selectedLedger, violationsView: opViolationsView} = ops
const cmd = useCommands()
const browse = useBrowse()
// Операции видов договоров (contract_kind_operation): пункты «Новая операция»
const kindOps = useKindOperations()

// Редактор договора открыт: null - закрыт, {contract: undefined, kind} - новый договор вида kind; savedId - договор, сохраненный в редакторе
const editor = ref<{ contract?: Contract; kind?: string; savedId?: string } | null>(null)
// Редактор операции открыт: kind - id операции договора (по нему выбирается диалог); batch не задана - новая операция; savedId - операция, сохраненная в редакторе
// copy - новая операция-копия образца («Дублировать»)
const opEditor = ref<{ kind: string; batch?: ContractBatch; copy?: OperationCopy; savedId?: string } | null>(null)
// Диалог «Создать черновики» по правилам напоминаний: образец - выбранная операция или последняя операция с правилами
const draftsDialog = ref<{ sample: ContractBatch; created: boolean } | null>(null)
// Диалог «Рассчитать платежи» по кредиту: created - черновики созданы
const paymentsDialog = ref<{ created: boolean } | null>(null)


// Разделитель: высота верхней части запоминается между запусками
const SPLITTER_PX = 8
const splitEl = ref<HTMLElement | null>(null)
const topPane = ref<HTMLElement | null>(null)
const split = useSplit(splitEl, topPane, SPLITTER_PX, {axis: 'y', table: VSPLIT_TABLE, key: VSPLIT_KEY, min: VSPLIT_MIN_PANE})

// Столбцы таблицы договоров: стабильные ключи для сохранения ширин
const columns = [
  NUMBER_COLUMN,
  {key: 'kind', defaultWidth: 120, minWidth: 40},
  {key: 'state', defaultWidth: 120, minWidth: 40},
  {key: 'analyticSet', defaultWidth: 220, minWidth: 40},
  {key: 'currency', defaultWidth: 90, minWidth: 40},
  {key: 'date_start', defaultWidth: 120, minWidth: 40},
  {key: 'date_end', defaultWidth: 120, minWidth: 40},
  {key: 'notify_date', defaultWidth: 220, minWidth: 40},
  {key: 'balance', defaultWidth: 150, minWidth: 40},
  {key: 'available', defaultWidth: 150, minWidth: 40},
  {key: 'rate', defaultWidth: 90, minWidth: 40},
  {key: 'note', defaultWidth: 260, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('contracts', columns)

// Столбцы таблицы операций
const opColumns = [
  NUMBER_COLUMN,
  {key: 'date_time', defaultWidth: 170, minWidth: 40},
  {key: 'operation', defaultWidth: 130, minWidth: 40},
  {key: 'status', defaultWidth: 120, minWidth: 40},
  {key: 'net', defaultWidth: 150, minWidth: 40},
  {key: 'note', defaultWidth: 260, minWidth: 40},
]
const opCols = useColumnWidths('contract_operations', opColumns)

const tableEl = ref<HTMLElement | null>(null)
const newContractMenu = ref<InstanceType<typeof DropdownPanel> | null>(null)
const newOperationMenu = ref<InstanceType<typeof DropdownPanel> | null>(null)
const opTableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())
const focusOpTable = (): void => void nextTick(() => opTableEl.value?.focus())

// Допустимость переходов решает backend; кнопки лишь не предлагают заведомо неподходящее по состоянию
const canEdit = computed(() => !!selected.value)
const canOpen = computed(() => selected.value?.state?.id === 'draft')
const canClose = computed(() => selected.value?.state?.id === 'open')

// Операции: изменять, удалять, проводить и отменять проведение можно у любой; дублировать и смотреть проводки ГК - у выплаты и операций вклада
const opSelected = ops.selected
const canOpEdit = computed(() => !!opSelected.value)
const canOpDelete = computed(() => !!opSelected.value && !opSelected.value.posted)
const canOpPost = canOpDelete
const canOpUnpost = computed(() => !!opSelected.value?.posted)
// Кредит: платежи создаются расчетом («Рассчитать платежи»), а не копиями по правилам напоминаний
const isLoan = computed(() => selected.value?.kind?.id === LOAN_KIND)
// Договор с поставщиком: у платежа свой диалог (id операции тот же, что у платежа по кредиту)
const isVendor = computed(() => selected.value?.kind?.id === VENDOR_KIND)
// «Создать черновики»: образец - выбранная операция с правилами напоминаний, иначе последняя такая операция договора (draftsSample)
const draftsSampleBatch = computed(() => draftsSample(selected.value, ops.batches.value, opSelected.value))
const canDrafts = computed(() => !!draftsSampleBatch.value)
// «Рассчитать платежи»: у открытого кредита
const canCalcPayments = computed(() => isLoan.value && selected.value?.state?.id === 'open')

// Пункты «Новая операция» - операции вида выбранного договора
const newOperationItems = computed(() => kindOps.of(selected.value?.kind?.id).map((o) => ({id: o.id, label: enumLabel('contract_operation', o)})))
watch(() => selected.value?.kind?.id, (k) => void (k && kindOps.load(k)), {immediate: true})

const openNew = (kind: string): void => {
  editor.value = {kind}
}
const showNewMenu = (): void => {
  if (cmd['contracts.new'].enabled.value) void newContractMenu.value?.show()
}
const openEdit = (): void => {
  const c = selected.value
  if (c) editor.value = {contract: c}
}
const openDrafts = (): void => {
  const b = draftsSampleBatch.value
  if (b) draftsDialog.value = {sample: b, created: false}
}
const openCalcPayments = (): void => {
  if (canCalcPayments.value) paymentsDialog.value = {created: false}
}
const openNewOperation = (kind: string): void => {
  if (selected.value) opEditor.value = {kind}
}
const openEditOperation = (): void => {
  const b = opSelected.value
  if (b) opEditor.value = {kind: b.operation?.id ?? PAYOUT_OPERATION, batch: b}
}

// Вкладка готова (виды договоров загружены): список «Создать» можно показать
let markReady: () => void = () => undefined
const ready = new Promise<void>((resolve) => (markReady = resolve))

// Команда создания (из меню или панели) прислала запрос: открывается список видов нового договора
watch(contractNewRequest, (req) => {
  if (!req) return
  contractNewRequest.value = null
  if (!editor.value) void ready.then(() => nextTick(showNewMenu))
}, {immediate: true})


// Горячие клавиши работают, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => !!editor.value || !!opEditor.value || !!draftsDialog.value || !!paymentsDialog.value || !!violationsView.value || !!opViolationsView.value || dialogs.anyOpen()

async function removeSelected(): Promise<void> {
  await list.removeSelected()
  focusTable()
}
async function removeOperation(): Promise<void> {
  await ops.removeSelected()
  focusOpTable()
}
// «Дублировать»: диалог создания операции того же вида, заполненный полями выбранной, с текущим моментом; сохраняет пользователь
function duplicateOperation(): void {
  const copy = ops.duplicateSource()
  if (copy) opEditor.value = {kind: copy.batch.operation?.id ?? PAYOUT_OPERATION, copy}
}

// Быстрый путь: операция открытия/закрытия создается и проводится; список операций перечитывается, если она создана
async function quickTransition(open: boolean): Promise<void> {
  const created = await (open ? list.open() : list.close())
  if (created) await ops.reload()
}

// Клавиши не зависят от того, где фокус. Договоры: F2 - список «Создать» (вид договора), F7 - изменить, F8 - удалить, F5 - обновить.
// Операции договора (с Ctrl): Ctrl+F2 - список «Новая операция», Ctrl+F7 - изменить, Ctrl+F8 - удалить, Ctrl+F6 - дублировать, Ctrl+F5 - обновить;
// F9 - провести, Shift+F9 - отменить проведение (эти клавиши есть только у операций)
function onWindowKeydown(e: KeyboardEvent): void {
  if (dialogOpen() || e.altKey || e.metaKey) return
  if (e.ctrlKey) {
    if (e.key === 'F8') {
      e.preventDefault()
      void removeOperation()
    } else if (e.key === 'F6') {
      e.preventDefault()
      duplicateOperation()
    } else if (e.key === 'F2') {
      e.preventDefault()
      // Выпадающий список операций вида договора
      void newOperationMenu.value?.show()
    } else if (e.key === 'F7') {
      e.preventDefault()
      openEditOperation()
    } else if (e.key === 'F5') {
      e.preventDefault()
      void ops.refresh()
    }
    return
  }
  if (e.key === 'F8') {
    e.preventDefault()
    void removeSelected()
  } else if (e.key === 'F2') {
    e.preventDefault()
    // Выпадающий список видов нового договора
    showNewMenu()
  } else if (e.key === 'F7') {
    e.preventDefault()
    openEdit()
  } else if (e.key === 'F5') {
    e.preventDefault()
    void list.refresh()
  } else if (e.key === 'F9') {
    e.preventDefault()
    void (e.shiftKey ? ops.unpost() : ops.post())
  }
}

// Навигация и Enter работают, когда фокус на таблице (в полях фильтра Enter ничего не открывает)
function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    openEdit()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  }
}
function onOpTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    openEditOperation()
  } else if (ops.onKey(e.key)) {
    e.preventDefault()
  }
}

function onEditorSaved(id: string): void {
  if (editor.value) editor.value.savedId = id
}
function onOpEditorSaved(id: string): void {
  if (opEditor.value) opEditor.value.savedId = id
}
function onDraftsCreated(): void {
  if (draftsDialog.value) draftsDialog.value.created = true
}
// После закрытия диалога черновиков список операций перечитывается (если что-то создано)
function closeDrafts(): void {
  const created = draftsDialog.value?.created
  draftsDialog.value = null
  if (created) void ops.refresh()
  focusOpTable()
}

function onPaymentsCreated(): void {
  if (paymentsDialog.value) paymentsDialog.value.created = true
}
function closePayments(): void {
  const created = paymentsDialog.value?.created
  paymentsDialog.value = null
  if (created) void ops.refresh()
  focusOpTable()
}

// «Изменить условия» из диалога договора: диалог договора закрывается, открывается новая операция изменения условий выбранного договора
function onEditorAmend(): void {
  closeEditor()
  openNewOperation(AMEND_OPERATION)
}

// После закрытия редактора список перечитывается, выбирается последний сохраненный договор, фокус возвращается к таблице
function closeEditor(): void {
  const id = editor.value?.savedId ?? editor.value?.contract?.id
  editor.value = null
  void list.refresh(id)
  focusTable()
}

// После закрытия редактора операции перечитываются она и договор (проведение могло изменить состояние), выбирается сохраненная операция
function closeOpEditor(): void {
  const saved = opEditor.value?.savedId
  const id = saved ?? opEditor.value?.batch?.id
  opEditor.value = null
  void ops.refresh(id)
  if (saved) void list.refresh()
  focusOpTable()
}

const browseAnalyticSet = (): Promise<void> => browse('analyticSets', list.loadReferences, (id) => (filter.analyticSet = id), filter.analyticSet)

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)
watch(opSelectedId, () =>
  nextTick(() => {
    const el = opTableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Справочники влияют на подписи: после закрытия их окон данные перечитываются
for (const open of [dialogs.currenciesOpen, dialogs.analyticSetsOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) {
      void list.refresh()
      void list.loadReferences()
    }
  })
}

// Вкладка создается при каждой активации: данные загружаются заново
onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  void list.init().finally(markReady)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="contracts">
    <div ref="splitEl" class="split" :class="{dragging: split.dragging.value}">
      <section ref="topPane" class="part top" :style="split.leftStyle.value">
        <div class="filter">
          <NumberFilter v-model="filter.number"/>
          <label>
            <span>{{ t('contract.filter.kind') }}</span>
            <select v-model="filter.kind" data-test="kind-filter">
              <option value="">{{ t('filter.all.kinds') }}</option>
              <option v-for="k in list.kindChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
            </select>
          </label>
          <label>
            <span>{{ t('contract.filter.state') }}</span>
            <select v-model="filter.state" data-test="state-filter">
              <option value="">{{ t('filter.all.states') }}</option>
              <option v-for="s in list.stateChoices.value" :key="s.id" :value="s.id">{{ s.label }}</option>
            </select>
          </label>
          <div class="field">
            <span>{{ t('contract.filter.analytic_set') }}</span>
            <PickerSelect v-model="filter.analyticSet" state-key="analyticSet" :options="list.analyticSetChoices.value" :empty-label="t('filter.all.analytic_sets')" browsable
                          :aria-label="t('contract.filter.analytic_set')" data-test="analytic-set-filter" @browse="browseAnalyticSet"/>
          </div>
        </div>

        <div class="bar">
          <DropdownPanel ref="newContractMenu" data-test="new" :label="t('contract.button.new')" :disabled="!cmd['contracts.new'].enabled.value" :title="hotkeyHint(t, 'toolbar.hint.contract_new', 'F2')">
            <template #default="{close}">
              <button v-for="k in list.kindChoices.value" :key="k.id" type="button" role="menuitem" class="menu-item" :data-test="`new-${k.id}`" @click="close(false); openNew(k.id)">{{ k.label }}</button>
            </template>
          </DropdownPanel>
          <button type="button" class="btn" data-test="edit" :title="hotkeyHint(t, 'toolbar.hint.contract_edit', 'F7')" :disabled="!canEdit" @click="openEdit">{{ t('contract.button.edit') }}</button>
          <button type="button" class="btn" data-test="delete" :title="hotkeyHint(t, 'toolbar.hint.contract_delete', 'F8')" :disabled="!canEdit" @click="removeSelected">{{ t('contract.button.delete') }}</button>
          <button type="button" class="btn" data-test="open" :title="t('contract.button.open_hint')" :disabled="!canOpen" @click="quickTransition(true)">{{ t('contract.button.open') }}</button>
          <button type="button" class="btn" data-test="close" :title="t('contract.button.close_hint')" :disabled="!canClose" @click="quickTransition(false)">{{ t('contract.button.close') }}</button>
          <button type="button" class="btn" data-test="refresh" :disabled="list.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="list.refresh()">{{ t('contract.button.refresh') }}</button>
        </div>

        <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
          <table :style="tableStyle">
            <colgroup>
              <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
            </colgroup>
            <thead>
            <tr>
              <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="resizerProps('number')"/></th>
              <th class="resizable">{{ t('contract.column.kind') }}<span class="col-resizer" v-bind="resizerProps('kind')"/></th>
              <th class="resizable">{{ t('contract.column.state') }}<span class="col-resizer" v-bind="resizerProps('state')"/></th>
              <th class="resizable">{{ t('contract.column.analytic_set') }}<span class="col-resizer" v-bind="resizerProps('analyticSet')"/></th>
              <th class="resizable">{{ t('contract.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
              <th class="resizable">{{ t('contract.column.date_start') }}<span class="col-resizer" v-bind="resizerProps('date_start')"/></th>
              <th class="resizable">{{ t('contract.column.date_end') }}<span class="col-resizer" v-bind="resizerProps('date_end')"/></th>
              <th class="resizable" :title="t('contract.column.notify_date_hint')">{{ t('contract.column.notify_date') }}<span class="col-resizer" v-bind="resizerProps('notify_date')"/></th>
              <th class="resizable num">{{ t('contract.column.balance') }}<span class="col-resizer" v-bind="resizerProps('balance')"/></th>
              <th class="resizable num" :title="t('contract.column.available_hint')">{{ t('contract.column.available') }}<span class="col-resizer" v-bind="resizerProps('available')"/></th>
              <th class="resizable num">{{ t('contract.column.rate') }}<span class="col-resizer" v-bind="resizerProps('rate')"/></th>
              <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
            </tr>
            </thead>
            <tbody>
            <tr v-for="row in rows" :key="row.id" class="contract-row" :class="{selected: row.id === selectedId}" :aria-selected="row.id === selectedId"
                @click="list.select(row.id)" @dblclick="list.select(row.id); openEdit()">
              <td>{{ row.id }}</td>
              <td>{{ row.kind }}</td>
              <td>{{ row.state }}</td>
              <td>{{ row.analyticSet }}</td>
              <td>{{ row.currency }}</td>
              <td>{{ row.dateStart }}</td>
              <td :class="{negative: row.overdue}" data-test="date-end">{{ row.dateEnd }}</td>
              <td :class="{'date-notify': !!row.notifyDate, overdue: row.notifyOverdue}" data-test="notify-date">{{ [row.notifyDate, row.notifyOperation].filter(Boolean).join(' ') }}</td>
              <td class="num" :class="{negative: row.debt}" data-test="balance">{{ row.balance }}</td>
              <td class="num" :class="{negative: row.overLimit}" data-test="available">{{ row.available }}</td>
              <td class="num">{{ row.rate }}</td>
              <td>{{ row.note }}</td>
            </tr>
            <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
              <td :colspan="columns.length">{{ t('contract.empty') }}</td>
            </tr>
            </tbody>
          </table>
        </div>
      </section>

      <div class="splitter" data-test="splitter" role="separator" aria-orientation="horizontal" tabindex="0" :aria-label="t('contract.splitter')"
           :aria-valuenow="split.left.value ?? undefined" @pointerdown="split.onPointerdown" @keydown="split.onKeydown"/>

      <section class="part bottom" data-test="operations">
        <p v-if="!selected" class="hint" data-test="operations-hint">{{ t('contract.operations.hint') }}</p>
        <template v-else>
          <div class="filter">
            <span class="caption" data-test="operations-title">{{ t('contract.operations.title', {id: selected.id}) }}</span>
          </div>
          <div class="bar">
            <DropdownPanel ref="newOperationMenu" data-test="op-new" :label="t('contract.operation.button.new')" :title="hotkeyHint(t, 'toolbar.hint.contract_op_new', 'Ctrl+F2')">
              <template #default="{close}">
                <button v-for="o in newOperationItems" :key="o.id" type="button" role="menuitem" class="menu-item" :data-test="`op-new-${o.id}`" @click="close(false); openNewOperation(o.id)">{{ o.label }}</button>
              </template>
            </DropdownPanel>
            <button type="button" class="btn" data-test="op-edit" :title="hotkeyHint(t, 'toolbar.hint.contract_op_edit', 'Ctrl+F7')" :disabled="!canOpEdit" @click="openEditOperation">{{ t('contract.button.edit') }}</button>
            <button type="button" class="btn" data-test="op-delete" :title="hotkeyHint(t, 'toolbar.hint.contract_op_delete', 'Ctrl+F8')" :disabled="!canOpDelete" @click="removeOperation">{{ t('contract.button.delete') }}</button>
            <button type="button" class="btn" data-test="op-post" :title="hotkeyHint(t, 'toolbar.hint.post', 'F9')" :disabled="!canOpPost" @click="ops.post()">{{ t('contract.button.post') }}</button>
            <button type="button" class="btn" data-test="op-unpost" :title="hotkeyHint(t, 'toolbar.hint.unpost', 'Shift+F9')" :disabled="!canOpUnpost" @click="ops.unpost()">{{ t('contract.button.unpost') }}</button>
            <button type="button" class="btn" data-test="op-duplicate" :title="hotkeyHint(t, 'toolbar.hint.contract_op_duplicate', 'Ctrl+F6')" :disabled="!selectedLedger" @click="duplicateOperation">{{ t('doc.duplicate') }}</button>
            <button type="button" class="btn" data-test="op-drafts" :title="t('contract.button.drafts_hint')" :disabled="!canDrafts" @click="openDrafts">{{ t('contract.button.drafts') }}</button>
            <button v-if="isLoan" type="button" class="btn" data-test="op-calc-payments" :title="t('contract.button.calc_payments_hint')" :disabled="!canCalcPayments"
                    @click="openCalcPayments">{{ t('contract.button.calc_payments') }}</button>
            <GlEntriesButton data-test="op-entries" :batch-id="selectedLedger?.ledger_batch_id ?? ''" :posted="!!selectedLedger?.posted"/>
            <button type="button" class="btn" data-test="op-refresh" :disabled="ops.loading.value" :title="hotkeyHint(t, 'toolbar.hint.contract_op_refresh', 'Ctrl+F5')" @click="ops.refresh()">{{ t('contract.button.refresh') }}</button>
          </div>

          <div ref="opTableEl" class="table-wrap" tabindex="0" @keydown="onOpTableKeydown">
            <table :style="opCols.tableStyle.value">
              <colgroup>
                <col v-for="c in opColumns" :key="c.key" :style="opCols.colStyle(c.key)">
              </colgroup>
              <thead>
              <tr>
                <th class="resizable">{{ t('doc.number') }}<span class="col-resizer" v-bind="opCols.resizerProps('number')"/></th>
                <th class="resizable">{{ t('contract.operations.column.date_time') }}<span class="col-resizer" v-bind="opCols.resizerProps('date_time')"/></th>
                <th class="resizable">{{ t('contract.operations.column.operation') }}<span class="col-resizer" v-bind="opCols.resizerProps('operation')"/></th>
                <th class="resizable">{{ t('contract.operations.column.status') }}<span class="col-resizer" v-bind="opCols.resizerProps('status')"/></th>
                <th class="resizable num">{{ t('contract.operations.column.net') }}<span class="col-resizer" v-bind="opCols.resizerProps('net')"/></th>
                <th class="resizable">{{ t('doc.note') }}<span class="col-resizer" v-bind="opCols.resizerProps('note')"/></th>
              </tr>
              </thead>
              <tbody>
              <tr v-for="row in ops.rows.value" :key="row.id" class="operation-row" :class="{selected: row.id === opSelectedId}" :aria-selected="row.id === opSelectedId"
                  @click="ops.select(row.id)" @dblclick="ops.select(row.id); openEditOperation()">
                <td>{{ row.id }}</td>
                <td>{{ row.dateTime }}</td>
                <td>{{ row.operation }}</td>
                <td>{{ t(row.posted ? 'contract.status.posted' : 'contract.status.not_posted') }}</td>
                <td class="num" :class="{'amount-minus': row.sign < 0}" data-test="op-amount">{{ row.net }}</td>
                <td :title="row.changes || undefined">{{ row.note }}</td>
              </tr>
              <tr v-if="ops.rows.value.length === 0 && ops.loaded.value" class="empty">
                <td :colspan="opColumns.length">{{ t('contract.operations.empty') }}</td>
              </tr>
              </tbody>
            </table>
          </div>
        </template>
      </section>
    </div>

    <ContractEditDialog v-if="editor" :contract="editor.contract" :kind="editor.kind" @close="closeEditor" @saved="onEditorSaved" @amend="onEditorAmend"/>
    <template v-if="opEditor && selected">
      <PayoutEditDialog v-if="opEditor.kind === PAYOUT_OPERATION" :contract="selected" :batch="opEditor.batch" :copy="opEditor.copy" @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <VendorDeliveryEditDialog v-else-if="isVendor && opEditor.kind === DELIVERY_OPERATION" :contract="selected" :batch="opEditor.batch" :copy="opEditor.copy"
                                @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <VendorPaymentEditDialog v-else-if="isVendor && isVendorPaymentOperation(opEditor.kind)" :contract="selected" :operation="opEditor.kind" :batch="opEditor.batch"
                               :copy="opEditor.copy" @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <DepositOperationEditDialog v-else-if="isAmountOperation(opEditor.kind)" :contract="selected" :operation="opEditor.kind" :batch="opEditor.batch" :copy="opEditor.copy"
                                  @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <LoanPaymentEditDialog v-else-if="opEditor.kind === LOAN_PAYMENT_OPERATION" :contract="selected" :batch="opEditor.batch" :copy="opEditor.copy"
                           @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <OtherPaymentEditDialog v-else-if="opEditor.kind === OTHER_PAYMENT_OPERATION" :contract="selected" :batch="opEditor.batch" :copy="opEditor.copy"
                            @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <AmendEditDialog v-else-if="opEditor.kind === AMEND_OPERATION" :contract="selected" :batch="opEditor.batch" @close="closeOpEditor" @saved="onOpEditorSaved"/>
      <StateOperationEditDialog v-else :contract="selected" :operation="opEditor.kind as StateOperationId" :batch="opEditor.batch"
                                @close="closeOpEditor" @saved="onOpEditorSaved"/>
    </template>
    <RemindDraftsDialog v-if="draftsDialog && selected" :contract="selected" :sample="draftsDialog.sample" @close="closeDrafts" @created="onDraftsCreated"/>
    <LoanPaymentsDialog v-if="paymentsDialog && selected" :contract="selected" @close="closePayments" @created="onPaymentsCreated"/>
    <BatchViolationsDialog v-if="violationsView" :title="violationsView.title" :lines="violationsView.lines" @close="list.closeViolations()"/>
    <BatchViolationsDialog v-if="opViolationsView" :title="opViolationsView.title" :lines="opViolationsView.lines" @close="ops.closeViolations()"/>
  </div>
</template>

<style scoped>
.contracts { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; }
.split { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.split.dragging { user-select: none; cursor: row-resize; }
.part { display: flex; flex-direction: column; gap: 8px; min-height: 0; min-width: 0; }
.top { flex: 0 0 50%; }
.bottom { flex: 1 1 0; min-height: 160px; }
.splitter { flex: none; height: 8px; cursor: row-resize; touch-action: none; background: linear-gradient(var(--border), var(--border)) center / 100% 1px no-repeat; }
.splitter:hover, .splitter:focus-visible, .dragging .splitter { background-color: var(--hover); }
.caption { align-self: center; font-weight: 600; }
.hint { margin: 0; padding: 8px 0; color: var(--text-disabled); }
.filter { display: flex; flex-wrap: wrap; gap: 12px; }
.filter > label, .filter > .field { display: flex; flex-direction: column; gap: 2px; }
.filter > .field { min-width: 200px; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
.table-wrap { flex: 1; min-height: 0; }
.menu-item { padding: 3px 12px; color: inherit; font: inherit; text-align: left; background: transparent; border: none; white-space: nowrap; cursor: pointer; }
.menu-item:hover:not(:disabled), .menu-item:focus { background: var(--hover); outline: none; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.negative { color: var(--danger); }
/* Суммы операций: уменьшающие остаток договора сдвинуты влево от остальных - положительные и отрицательные стоят в разных визуальных столбцах */
.amount-minus { padding-right: 4.5em; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
