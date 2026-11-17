<script setup lang="ts">
import {computed, ref} from 'vue'
import type {Account, Batch, Counterparty} from '@/api/gen/ledger'
import AmountInput from '@/components/AmountInput.vue'
import ComboBox from '@/components/ComboBox.vue'
import DateTimeInput from '@/components/DateTimeInput.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useBatchForm} from './batchForm'

// Редактор операции: создание (batch не задан), изменение непроведенной или просмотр проведенной
const props = withDefaults(defineProps<{ batch?: Batch; accounts: readonly Account[]; counterparties?: readonly Counterparty[] }>(), {batch: undefined, counterparties: () => []})
// saved - id операции после сохранения/проведения/снятия (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const {t} = useI18n()
const shell = useShell()
const form = useBatchForm(props.batch, () => props.accounts, () => props.counterparties)
const {lines, posted, busy, totals, generalErrors} = form

const title = computed(() => (posted.value ? t('dialog.batch_edit.title_view') : props.batch ? t('dialog.batch_edit.title_edit') : t('dialog.batch_edit.title_new')))
const currentKey = ref<number | null>(null)
// Столбцы сетки: стабильные ключи для сохранения ширин; столбец кнопки удаления фиксированный и не входит в список
const columns = [
  {key: 'account', defaultWidth: 170, minWidth: 80},
  {key: 'name', defaultWidth: 240, minWidth: 40},
  {key: 'currency', defaultWidth: 80, minWidth: 40},
  {key: 'counterparty', defaultWidth: 200, minWidth: 80},
  {key: 'debit', defaultWidth: 130, minWidth: 60},
  {key: 'credit', defaultWidth: 130, minWidth: 60},
]
const DEL_WIDTH = 32
const {colStyle, tableStyle, resizerProps} = useColumnWidths('batch_lines', columns)
const gridStyle = computed(() => ({width: `calc(${tableStyle.value.width} + ${DEL_WIDTH}px)`}))
const nameOf = (line: (typeof lines.value)[number]): string => form.accountOf(line)?.name ?? ''
const currencyOf = (line: {account: string}): string => form.accountOf(line)?.currency?.id ?? ''

async function onSave(): Promise<void> {
  if (posted.value) return
  if (await form.save()) emit('saved', form.batchId.value)
}

async function onPost(): Promise<void> {
  if (posted.value) return
  if (await form.post()) {
    emit('saved', form.batchId.value)
    emit('close')
  }
}

async function onUnpost(): Promise<void> {
  if (!posted.value) return
  if (await form.unpost()) emit('saved', form.batchId.value)
}

// F9 - провести, Shift+F9 - снять проведение, Ctrl+Delete - удалить текущую строку; Ctrl+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F9') {
    e.preventDefault()
    void (e.shiftKey ? onUnpost() : onPost())
  } else if (e.key === 'Delete' && e.ctrlKey && !posted.value && currentKey.value !== null) {
    e.preventDefault()
    form.removeLine(currentKey.value)
    currentKey.value = null
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="batch_edit" submit-on-ctrl-enter default-width="min(980px, 80vw)" default-height="min(640px, 85vh)"
              @close="emit('close')" @submit="onSave" @keydown="onKeydown">
    <div class="batch-form">
      <p v-if="posted" class="notice">{{ t('batches.view_notice') }}</p>
      <div class="head">
        <label>
          <span>{{ t('batches.field.date_time') }}</span>
          <DateTimeInput v-model:date="form.date.value" v-model:time="form.time.value" :readonly="posted" :aria-label="t('batches.field.date_time')"/>
        </label>
      </div>
      <label class="notes">
        <span>{{ t('batches.field.notes') }}</span>
        <textarea v-model="form.notes.value" rows="2" :readonly="posted"/>
      </label>

      <div class="table-wrap grid-wrap">
        <table class="grid" :style="gridStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
            <col :style="{ width: `${DEL_WIDTH}px` }">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('batches.grid.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
            <th class="resizable">{{ t('batches.grid.account_name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('batches.grid.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
            <th class="resizable">{{ t('batches.grid.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
            <th class="resizable num">{{ t('batches.grid.debit') }}<span class="col-resizer" v-bind="resizerProps('debit')"/></th>
            <th class="resizable num">{{ t('batches.grid.credit') }}<span class="col-resizer" v-bind="resizerProps('credit')"/></th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" @focusin="currentKey = line.key">
            <template v-if="posted">
              <td>{{ line.account }}</td>
              <td class="name">{{ nameOf(line) }}</td>
              <td>{{ currencyOf(line) }}</td>
              <td class="name">{{ line.counterparty }}</td>
              <td class="num">{{ line.debit }}</td>
              <td class="num">{{ line.credit }}</td>
              <td/>
            </template>
            <template v-else>
              <td>
                <ComboBox :model-value="line.account" :options="form.accountSuggestions(line)" :invalid="!!form.rowError(line, 'account')"
                          :title="form.rowError(line, 'account') || undefined" @update:model-value="form.setAccount(line, $event)"/>
                <p v-if="form.rowError(line, 'account')" class="cell-error" role="alert">{{ form.rowError(line, 'account') }}</p>
              </td>
              <td class="name">{{ nameOf(line) }}</td>
              <td>{{ currencyOf(line) }}</td>
              <td>
                <ComboBox :model-value="line.counterparty" :options="form.counterpartyChoices(line)" :disabled="!form.counterpartyEnabled(line)"
                          :placeholder="form.counterpartyHint(line)" :invalid="!!form.rowError(line, 'counterparty')" :aria-label="t('batches.grid.counterparty')"
                          :title="form.rowError(line, 'counterparty') || form.counterpartyHint(line) || undefined"
                          @update:model-value="form.setCounterparty(line, $event)"/>
                <p v-if="form.rowError(line, 'counterparty')" class="cell-error" role="alert">{{ form.rowError(line, 'counterparty') }}</p>
              </td>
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
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" :title="t('batches.grid.delete_row')" :aria-label="t('batches.grid.delete_row')"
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
    </div>
    <template #footer>
      <template v-if="posted">
        <button type="button" class="btn" :disabled="busy" :title="`${t('batches.button.unpost')} (Shift+F9)`" @click="onUnpost">{{ t('batches.button.unpost') }} (Shift+F9)</button>
      </template>
      <template v-else>
        <button type="button" class="btn" :disabled="busy" :title="`${t('dialog.save')} (Ctrl+Enter)`" @click="onSave">{{ t('dialog.save') }} (Ctrl+Enter)</button>
        <button type="button" class="btn" :disabled="busy" :title="`${t('batches.button.post')} (F9)`" @click="onPost">{{ t('batches.button.post') }} (F9)</button>
      </template>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.batch-form { flex: 1; display: flex; flex-direction: column; gap: 8px; min-width: 560px; }
.notice { margin: 0; color: var(--text-disabled); }
.head { display: flex; flex-wrap: wrap; gap: 12px; }
label { display: flex; flex-direction: column; gap: 2px; }
.notes textarea { resize: vertical; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
table { border-collapse: collapse; }
.grid { table-layout: fixed; min-width: 100%; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.grid td.name { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; padding-top: 6px; }
th { position: sticky; top: 0; z-index: 1; background: var(--chrome-bg); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.totals { width: auto; align-self: flex-start; min-width: 360px; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.grid td input { width: 100%; box-sizing: border-box; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { padding: 0 6px; border: 0; background: none; color: inherit; font: inherit; cursor: pointer; }
.row-del:hover { color: var(--danger); }
.totals caption { text-align: left; font-weight: 600; padding-bottom: 2px; }
.off { color: var(--danger); }
.errors { color: var(--danger); }
.errors p { margin: 0 0 4px; }
</style>
