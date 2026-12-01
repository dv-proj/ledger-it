<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import {type Batch, PostedFilter} from '@/api/gen/batch'
import {batchService} from '@/api/rpc'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {batchRows, type LineRow} from './rows'

// Просмотр операции главной книги (только чтение): шапка (дата, тип, примечание) и проводки.
// Операция загружается по id: отдельного запроса одной операции нет, поэтому берется список с фильтром по номеру и выбирается точное совпадение
const props = defineProps<{ batchId: string }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()

const batch = ref<Batch | null>(null)
const loaded = ref(false)

const lines = computed<LineRow[]>(() => {
  if (!batch.value) return []
  const fmt = {decimalSeparator: shell.decimalSeparator.value, codeSeparator: shell.codeSeparator.value, dateTime: shell.formatDateTime}
  return batchRows([batch.value], new Set(), fmt).filter((r): r is LineRow => r.kind === 'line')
})

onMounted(async () => {
  try {
    const res = await batchService.listBatches({
      date_from: '0', date_to: '0', account_id: '0', analytic_set_id: '0', posted: PostedFilter.POSTED_FILTER_UNSPECIFIED, operation_ids: [], number: props.batchId,
    })
    batch.value = res.batches.find((b) => b.id === props.batchId) ?? null
    loaded.value = true
  } catch (err) {
    dialogs.showError(err)
    emit('close')
  }
})
</script>

<template>
  <!-- Клавиши диалога не доходят до вкладки под ним (F7, F8 и т. п.) -->
  <BaseDialog :title="t('batches.view.title', {id: batchId})" resizable default-width="min(1000px, 90vw)" default-height="min(480px, 80vh)" @close="emit('close')" @keydown.stop>
    <p v-if="loaded && !batch" class="notice" data-test="not-found">{{ t('batches.view.not_found') }}</p>
    <div v-else-if="batch" class="view">
      <div class="head">
        <label>
          <span>{{ t('batches.field.date_time') }}</span>
          <input type="text" readonly :value="shell.formatDateTime(batch.date_time)" data-test="date-time">
        </label>
        <label>
          <span>{{ t('batches.field.operation') }}</span>
          <input type="text" readonly :value="batch.operation?.label ?? ''" data-test="operation">
        </label>
      </div>
      <label class="notes">
        <span>{{ t('batches.field.notes') }}</span>
        <textarea rows="2" readonly :value="batch.notes" data-test="notes"/>
      </label>
      <div class="table-wrap grid-wrap">
        <table class="grid">
          <thead>
          <tr>
            <th>{{ t('batches.grid.account') }}</th>
            <th>{{ t('batches.grid.currency') }}</th>
            <th class="num">{{ t('batches.grid.debit') }}</th>
            <th class="num">{{ t('batches.grid.credit') }}</th>
            <th>{{ t('batches.grid.analytic_set') }}</th>
            <th>{{ t('batches.grid.location') }}</th>
            <th>{{ t('batches.grid.item') }}</th>
            <th class="num">{{ t('batches.grid.qty') }}</th>
            <th>{{ t('batches.grid.lot') }}</th>
            <th>{{ t('batches.grid.line_note') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="l in lines" :key="l.key" class="line">
            <td>{{ l.account }}</td>
            <td>{{ l.currency }}</td>
            <td class="num">{{ l.debit }}</td>
            <td class="num">{{ l.credit }}</td>
            <td>{{ l.analyticSet }}</td>
            <td>{{ l.location }}</td>
            <td>{{ l.item }}</td>
            <td class="num">{{ l.qty }}</td>
            <td data-test="lot">{{ l.lot }}</td>
            <td data-test="line-note">{{ l.note }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
  </BaseDialog>
</template>

<style scoped>
.view { flex: 1; display: flex; flex-direction: column; gap: 8px; min-width: 560px; }
.notice { margin: 0; color: var(--text-disabled); }
.head { display: flex; flex-wrap: wrap; gap: 12px; }
label { display: flex; flex-direction: column; gap: 2px; }
.notes textarea { resize: vertical; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
table { border-collapse: collapse; min-width: 100%; }
th, td { padding: 3px 6px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
</style>
