<script setup lang="ts">
import {nextTick, onMounted, ref, watch} from 'vue'
import type {ItemLot} from '@/api/gen/itemlot'
import {openBatch} from '@/batches/openTab'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useI18n} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {useLotEntries} from './itemLotsList'

// Проводки главной книги партии FIFO (только чтение): строка на проводку по дате операции.
// Двойной щелчок или Enter по строке открывает ее операцию во вкладке проводок ГК и закрывает окно
const props = defineProps<{ lotId: string; unit: ItemLot['unit'] }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const {rows, loaded, load} = useLotEntries(() => props.lotId, () => props.unit)
const selectedId = ref('')
const tableEl = ref<HTMLElement | null>(null)

function openRow(batchId: string): void {
  openBatch(batchId)
  emit('close')
}

function move(delta: number): void {
  const list = rows.value
  if (list.length === 0) return
  const index = list.findIndex((r) => r.id === selectedId.value)
  const next = index < 0 ? 0 : Math.min(Math.max(index + delta, 0), list.length - 1)
  selectedId.value = list[next]!.id
}

function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    const row = rows.value.find((r) => r.id === selectedId.value)
    if (!row) return
    e.preventDefault()
    openRow(row.batchId)
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    move(e.key === 'ArrowDown' ? 1 : -1)
  }
}

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

onMounted(async () => {
  if (!(await load())) {
    emit('close')
    return
  }
  selectedId.value = rows.value[0]?.id ?? ''
  await nextTick()
  tableEl.value?.focus()
})
</script>

<template>
  <!-- Клавиши диалога не доходят до вкладки под ним -->
  <BaseDialog :title="t('item_lots.entries.title', {id: lotId})" :icon="WINDOW_ICONS.itemLots" resizable default-width="min(1000px, 90vw)" default-height="min(480px, 80vh)"
              @close="emit('close')" @keydown.stop>
    <div class="view">
      <p class="hint">{{ t('item_lots.entries.open_hint') }}</p>
      <div ref="tableEl" class="table-wrap grid-wrap" tabindex="0" data-test="entries-grid" @keydown="onTableKeydown">
        <table>
          <thead>
          <tr>
            <th class="num">{{ t('item_lots.entries.column.batch') }}</th>
            <th>{{ t('item_lots.entries.column.date') }}</th>
            <th>{{ t('item_lots.entries.column.operation') }}</th>
            <th>{{ t('item_lots.entries.column.account') }}</th>
            <th>{{ t('item_lots.entries.column.location') }}</th>
            <th class="num">{{ t('item_lots.entries.column.qty') }}</th>
            <th class="num">{{ t('item_lots.entries.column.amount') }}</th>
            <th>{{ t('item_lots.entries.column.note') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="r in rows" :key="r.id" :class="{selected: r.id === selectedId}" :aria-selected="r.id === selectedId"
              @click="selectedId = r.id" @dblclick="openRow(r.batchId)">
            <td class="num">{{ r.batchId }}</td>
            <td>{{ r.date }}</td>
            <td>{{ r.operation }}</td>
            <td>{{ r.account }}</td>
            <td>{{ r.location }}</td>
            <td class="num">{{ r.quantity }}</td>
            <td class="num">{{ r.amount }}</td>
            <td>{{ r.note }}</td>
          </tr>
          <tr v-if="loaded && rows.length === 0" class="empty">
            <td colspan="8">{{ t('item_lots.entries.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
  </BaseDialog>
</template>

<style scoped>
.view { flex: 1; display: flex; flex-direction: column; gap: 8px; min-width: 560px; }
.hint { margin: 0; font-size: 12px; color: var(--text-disabled); }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
table { border-collapse: collapse; min-width: 100%; }
th, td { padding: 3px 6px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
