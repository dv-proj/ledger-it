<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Batch} from '@/api/gen/batch'
import type {AnalyticSet} from '@/api/gen/analytic'
import AmountInput from '@/components/AmountInput.vue'
import {useBrowse} from '@/catalog/browse'
import DateTimeField from '@/components/DateTimeField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {limitQtyInput} from '@/format/scaled'
import {useI18n} from '@/i18n'
import {encodeLotPickContext} from '@/itemlots/itemLotsList'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useBatchForm} from './batchForm'

// Редактор операции: создание (batch не задан), изменение непроведенной или просмотр проведенной
// reloadAnalyticSets - перечитать список наборов аналитик после работы с окном справочника наборов аналитик (кнопка "...")
// reloadAccounts - перечитать список счетов после создания счета кнопкой "+" в ячейке счета
const props = withDefaults(defineProps<{ batch?: Batch; accounts: readonly Account[]; analyticSets?: readonly AnalyticSet[]; reloadAnalyticSets?: () => Promise<void>; reloadAccounts?: () => Promise<void> }>(), {batch: undefined, analyticSets: () => [], reloadAnalyticSets: undefined, reloadAccounts: undefined})
// saved - id операции после сохранения/проведения/снятия (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const {t} = useI18n()
const shell = useShell()
const form = useBatchForm(props.batch, () => props.accounts, () => props.analyticSets)
const {lines, posted, auto, viewOnly, busy, totals, generalErrors} = form
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/проведения; подписи - как у столбцов сетки
const report = useFormViolationReport(form, {
  tr: t, root: formEl,
  titles: {save: 'batches.violations.title_save', post: 'batches.violations.title_post', unpost: 'batches.violations.title_unpost'},
  captions: {
    line: {
      account: 'batches.grid.account', amount: 'doc.violations.amount', analyticSet: 'batches.grid.analytic_set', location: 'batches.grid.location',
      item: 'batches.grid.item', qty: 'batches.grid.qty', lot: 'batches.grid.lot',
    },
  },
})
const violationAction = () => form.violationAction.value

const title = computed(() => (viewOnly.value ? t('dialog.batch_edit.title_view') : props.batch ? t('dialog.batch_edit.title_edit') : t('dialog.batch_edit.title_new')))
// Кнопка "..." в ячейке набора аналитик: окно справочника в режиме выбора; выбранный набор аналитик подставляется в строку
const browse = useBrowse()
const browseAnalyticSet = (line: (typeof lines.value)[number]): Promise<void> =>
  browse('analyticSets', async () => void (await props.reloadAnalyticSets?.()), (id) => form.setAnalyticSet(line, form.analyticSetCodeOf(id)))
// Кнопки "..." в ячейках места хранения и номенклатуры: окно справочника в режиме выбора; после него списки перечитываются
const browseLocation = (line: (typeof lines.value)[number]): Promise<void> => browse('locations', form.loadLocations, (id) => form.setLocation(line, id))
const browseItem = (line: (typeof lines.value)[number]): Promise<void> => browse('items', form.loadItems, (id) => form.setItem(line, id))
// Кнопка "..." в ячейке партии: окно партий номенклатуры строки в режиме выбора (остаток - по складу строки; в нем же можно
// создать партию этой операции, если она уже сохранена); после него партии перечитываются
const browseLot = (line: (typeof lines.value)[number]): Promise<void> =>
  browse('itemLots', () => form.loadLots([line]), (id) => form.setLot(line, id),
    encodeLotPickContext({itemId: line.item, locationId: line.location, batchId: form.batchId.value === '0' ? '' : form.batchId.value}))
// Кнопка "..." в ячейке счета: окно счетов в режиме выбора (там же можно создать или изменить счет); после него список счетов
// перечитывается и выбранный счет подставляется в строку
const browseAccount = (line: (typeof lines.value)[number]): Promise<void> =>
  browse('accounts', async () => void (await props.reloadAccounts?.()), (id) => {
    const code = form.accountCodeOf(id)
    if (code !== '') form.setAccount(line, code)
  })
const currentKey = ref<number | null>(null)
// Столбцы сетки: стабильные ключи для сохранения ширин; столбец кнопки удаления фиксированный и не входит в список.
// Минимальные ширины подобраны так, чтобы содержимое не схлопывалось: при нехватке места сетка прокручивается по горизонтали
const columns = [
  {key: 'account', defaultWidth: 170, minWidth: 100},
  {key: 'name', defaultWidth: 200, minWidth: 100},
  {key: 'currency', defaultWidth: 80, minWidth: 60},
  {key: 'debit', defaultWidth: 130, minWidth: 90},
  {key: 'credit', defaultWidth: 130, minWidth: 90},
  {key: 'analyticSet', defaultWidth: 200, minWidth: 120},
  {key: 'location', defaultWidth: 170, minWidth: 110},
  {key: 'item', defaultWidth: 260, minWidth: 140},
  {key: 'qty', defaultWidth: 120, minWidth: 80},
  {key: 'unit', defaultWidth: 70, minWidth: 50},
  {key: 'lot', defaultWidth: 200, minWidth: 90},
  {key: 'note', defaultWidth: 200, minWidth: 80},
]
const DEL_WIDTH = 32
const {colStyle, tableStyle, resizerProps} = useColumnWidths('batch_lines', columns)
const gridStyle = computed(() => ({width: `calc(${tableStyle.value.width} + ${DEL_WIDTH}px)`}))
// Ввод количества: ограничивается числом знаков дроби единицы номенклатуры; значение в поле правится явно (модель может остаться прежней)
function onQtyInput(line: (typeof lines.value)[number], e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitQtyInput(input.value, form.qtyDigitsOf(line), shell.decimalSeparator.value)
  if (limited !== input.value) input.value = limited
  form.setQty(line, limited)
}
const nameOf = (line: (typeof lines.value)[number]): string => form.accountOf(line)?.name ?? ''
const currencyOf = (line: {account: string}): string => form.accountOf(line)?.currency?.id ?? ''

async function onSave(): Promise<void> {
  if (viewOnly.value) return
  if (await report.run(form.save, violationAction)) emit('saved', form.batchId.value)
}

async function onPost(): Promise<void> {
  if (viewOnly.value) return
  if (await report.run(form.post, violationAction)) {
    emit('saved', form.batchId.value)
    emit('close')
  }
}

async function onUnpost(): Promise<void> {
  if (!posted.value || auto) return
  if (await report.run(form.unpost, violationAction)) emit('saved', form.batchId.value)
}

// Shift+F9 - снять проведение, Ctrl+F8 - удалить текущую строку; Ctrl+Enter и Ctrl+Shift+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F9' && e.shiftKey) {
    e.preventDefault()
    void onUnpost()
  } else if (e.key === 'F8' && e.ctrlKey && !viewOnly.value && currentKey.value !== null) {
    e.preventDefault()
    form.removeLine(currentKey.value)
    currentKey.value = null
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="batch_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(1200px, 90vw)" default-height="min(640px, 85vh)"
              @close="emit('close')" @submit="onSave" @alt-submit="onPost" @keydown="onKeydown">
    <div ref="formEl" class="batch-form">
      <p v-if="auto" class="notice" data-test="auto-notice">{{ t('batches.auto_notice', {operation: batch?.operation?.label ?? ''}) }}</p>
      <p v-else-if="posted" class="notice">{{ t('batches.view_notice') }}</p>
      <div class="head">
        <label>
          <span>{{ t('batches.field.date_time') }}</span>
          <DateTimeField v-model="form.dateTime.value" :readonly="viewOnly" :invalid="!form.dateTimeValid.value" :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value"
                         :aria-label="t('batches.field.date_time')"/>
        </label>
      </div>
      <label class="notes">
        <span>{{ t('batches.field.notes') }}</span>
        <textarea v-model="form.notes.value" rows="2" :readonly="viewOnly"/>
      </label>

      <label v-if="!viewOnly" class="auto-lots" :title="t('batches.auto_lots_hint')">
        <input v-model="form.createLots.value" type="checkbox" data-test="create-lots">
        <span>{{ t('batches.auto_lots') }}</span>
      </label>

      <div class="table-wrap grid-wrap">
        <table v-grid-nav class="grid" :style="gridStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
            <col :style="{ width: `${DEL_WIDTH}px` }">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('batches.grid.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
            <th class="resizable">{{ t('batches.grid.account_name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('batches.grid.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
            <th class="resizable num">{{ t('batches.grid.debit') }}<span class="col-resizer" v-bind="resizerProps('debit')"/></th>
            <th class="resizable num">{{ t('batches.grid.credit') }}<span class="col-resizer" v-bind="resizerProps('credit')"/></th>
            <th class="resizable">{{ t('batches.grid.analytic_set') }}<span class="col-resizer" v-bind="resizerProps('analyticSet')"/></th>
            <th class="resizable">{{ t('batches.grid.location') }}<span class="col-resizer" v-bind="resizerProps('location')"/></th>
            <th class="resizable">{{ t('batches.grid.item') }}<span class="col-resizer" v-bind="resizerProps('item')"/></th>
            <th class="resizable num">{{ t('batches.grid.qty') }}<span class="col-resizer" v-bind="resizerProps('qty')"/></th>
            <th class="resizable">{{ t('batches.grid.unit') }}<span class="col-resizer" v-bind="resizerProps('unit')"/></th>
            <th class="resizable">{{ t('batches.grid.lot') }}<span class="col-resizer" v-bind="resizerProps('lot')"/></th>
            <th class="resizable">{{ t('batches.grid.line_note') }}<span class="col-resizer" v-bind="resizerProps('note')"/></th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" @focusin="currentKey = line.key">
            <template v-if="viewOnly">
              <td>{{ line.account }}</td>
              <td class="name">{{ nameOf(line) }}</td>
              <td>{{ currencyOf(line) }}</td>
              <td class="num">{{ line.debit }}</td>
              <td class="num">{{ line.credit }}</td>
              <td class="name">{{ line.analyticSet }}</td>
              <td class="name">{{ form.locationText(line) }}</td>
              <td class="name">{{ form.itemText(line) }}</td>
              <td class="num">{{ line.qty }}</td>
              <td class="name">{{ form.unitCodeOf(line) }}</td>
              <td class="name" data-test="lot">{{ form.lotText(line) }}</td>
              <td class="name" data-test="line-note">{{ line.note }}</td>
              <td/>
            </template>
            <template v-else>
              <td>
                <PickerSelect :model-value="line.account" state-key="account" :options="form.accountChoices.value" :empty-label="t('picker.not_set')" browsable
                              :invalid="!!form.rowError(line, 'account')" :aria-label="t('batches.grid.account')" :title="form.rowError(line, 'account') || undefined" data-test="account"
                              @update:model-value="form.setAccount(line, $event)" @browse="browseAccount(line)"/>
                <p v-if="form.rowError(line, 'account')" class="cell-error" role="alert">{{ form.rowError(line, 'account') }}</p>
              </td>
              <td class="name">{{ nameOf(line) }}</td>
              <td>{{ currencyOf(line) }}</td>
              <td>
                <AmountInput :model-value="line.debit" :digits="form.digitsOf(line)" :separator="shell.decimalSeparator.value"
                             :invalid="!!form.rowError(line, 'amount')" :aria-label="t('batches.grid.debit')"
                             @update:model-value="form.setDebit(line, $event)"/>
                <p v-if="form.rowError(line, 'amount')" class="cell-error" role="alert">{{ form.rowError(line, 'amount') }}</p>
              </td>
              <td>
                <AmountInput :model-value="line.credit" :digits="form.digitsOf(line)" :separator="shell.decimalSeparator.value"
                             :aria-label="t('batches.grid.credit')" @update:model-value="form.setCredit(line, $event)"/>
              </td>
              <td>
                <PickerSelect :model-value="line.analyticSet" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="t('picker.not_set')" browsable
                              :invalid="!!form.rowError(line, 'analyticSet')"
                              :aria-label="t('batches.grid.analytic_set')" :title="form.rowError(line, 'analyticSet') || undefined" data-test="analyticSet"
                              @update:model-value="form.setAnalyticSet(line, $event)" @browse="browseAnalyticSet(line)"/>
                <p v-if="form.rowError(line, 'analyticSet')" class="cell-error" role="alert">{{ form.rowError(line, 'analyticSet') }}</p>
              </td>
              <td>
                <PickerSelect :model-value="line.location" state-key="location" :options="form.locationChoices.value" :empty-label="t('picker.not_set')" browsable
                              :invalid="!!form.rowError(line, 'location')" :aria-label="t('batches.grid.location')" :title="form.rowError(line, 'location') || undefined" data-test="location"
                              @update:model-value="form.setLocation(line, $event)" @browse="browseLocation(line)"/>
                <p v-if="form.rowError(line, 'location')" class="cell-error" role="alert">{{ form.rowError(line, 'location') }}</p>
              </td>
              <td>
                <PickerSelect :model-value="line.item" state-key="item" :options="form.itemChoiceList.value" :empty-label="t('picker.not_set')" browsable
                              :invalid="!!form.rowError(line, 'item')" :aria-label="t('batches.grid.item')" :title="form.rowError(line, 'item') || undefined" data-test="item"
                              @update:model-value="form.setItem(line, $event)" @browse="browseItem(line)"/>
                <p v-if="form.rowError(line, 'item')" class="cell-error" role="alert">{{ form.rowError(line, 'item') }}</p>
              </td>
              <td>
                <input :value="line.qty" type="text" inputmode="decimal" autocomplete="off" class="qty" data-test="qty" :disabled="line.item === ''"
                       :aria-invalid="!!form.rowError(line, 'qty') || undefined" :aria-label="t('batches.grid.qty')" :title="form.rowError(line, 'qty') || undefined"
                       @input="onQtyInput(line, $event)">
                <p v-if="form.rowError(line, 'qty')" class="cell-error" role="alert">{{ form.rowError(line, 'qty') }}</p>
              </td>
              <td class="name">{{ form.unitCodeOf(line) }}</td>
              <td>
                <PickerSelect :model-value="line.lot" state-key="lot" :options="form.lotChoices(line)" :empty-label="t('picker.not_set')" browsable
                              :disabled="!form.lotEnabled(line)" :invalid="!!form.rowError(line, 'lot')" :aria-label="t('batches.grid.lot')"
                              :title="form.rowError(line, 'lot') || undefined" data-test="lot"
                              @update:model-value="form.setLot(line, $event)" @browse="browseLot(line)"/>
                <p v-if="form.rowError(line, 'lot')" class="cell-error" role="alert">{{ form.rowError(line, 'lot') }}</p>
              </td>
              <td>
                <input :value="line.note" type="text" autocomplete="off" class="line-note" data-test="line-note" :aria-label="t('batches.grid.line_note')"
                       @input="form.setNote(line, ($event.target as HTMLInputElement).value)">
              </td>
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" :title="hotkeyHint(t, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="t('batches.grid.delete_row')"
                        @click="form.removeLine(line.key)">×</button>
              </td>
            </template>
          </tr>
          </tbody>
        </table>
      </div>

      <table v-if="totals.length > 0" class="totals">
        <caption>{{ t('batches.totals.title') }}</caption>
        <thead>
        <tr>
          <th>{{ t('batches.totals.currency') }}</th>
          <th class="num">{{ t('batches.totals.debit') }}</th>
          <th class="num">{{ t('batches.totals.credit') }}</th>
          <th class="num">{{ t('batches.totals.difference') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in totals" :key="row.currency">
          <td>{{ row.currency }}</td>
          <td class="num">{{ row.debit }}</td>
          <td class="num">{{ row.credit }}</td>
          <td class="num" :class="{ off: !row.balanced }">{{ row.difference }}</td>
        </tr>
        </tbody>
      </table>

      <div v-if="generalErrors.length > 0" class="errors" role="alert">
        <p v-for="(text, i) in generalErrors" :key="i">{{ text }}</p>
      </div>
      <ViolationsDialog v-if="report.view.value" :title="report.view.value.title" :lines="report.view.value.lines" @close="report.close"/>
    </div>
    <template #footer>
      <template v-if="viewOnly">
        <button v-if="!auto" type="button" class="btn" :disabled="busy" :title="hotkeyHint(t, 'dialog.hint.unpost', 'Shift+F9')" @click="onUnpost">{{ t('batches.button.unpost') }}</button>
      </template>
      <template v-else>
        <button type="button" class="btn" :disabled="busy" :title="hotkeyHint(t, 'dialog.hint.save', 'Ctrl+Enter')" @click="onSave">{{ t('dialog.save') }}</button>
        <button type="button" class="btn" data-test="post" :disabled="busy" :title="hotkeyHint(t, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter')" @click="onPost">{{ t('batches.button.post') }}</button>
      </template>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.batch-form { flex: 1; display: flex; flex-direction: column; gap: 8px; min-width: 560px; }
.notice { margin: 0; color: var(--text-disabled); }
.head { display: flex; flex-wrap: wrap; gap: 12px; }
label { display: flex; flex-direction: column; gap: 2px; }
.notes textarea { resize: vertical; }
label.auto-lots { flex-direction: row; align-items: center; gap: 6px; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
table { border-collapse: collapse; }
.grid { table-layout: fixed; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.grid td.name { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; padding-top: 6px; }
th { position: sticky; top: 0; z-index: 1; background: var(--chrome-bg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.totals { width: auto; align-self: flex-start; min-width: 360px; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.grid td input { width: 100%; box-sizing: border-box; }
.qty { text-align: right; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { padding: 0 6px; border: 0; background: none; color: inherit; font: inherit; cursor: pointer; }
.row-del:hover { color: var(--danger); }
.totals caption { text-align: left; font-weight: 600; padding-bottom: 2px; }
.off { color: var(--danger); }
.errors { color: var(--danger); }
.errors p { margin: 0 0 4px; }
</style>
