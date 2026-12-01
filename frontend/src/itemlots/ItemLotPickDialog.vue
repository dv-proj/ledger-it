<script setup lang="ts">
import {computed, nextTick, onMounted, ref, shallowRef, watch} from 'vue'
import type {ItemLot} from '@/api/gen/itemlot'
import {itemLotService} from '@/api/rpc'
import {violationText} from '@/catalog/violationText'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {decodeLotPickContext, itemLotsOfItemRequest, toItemLotRow, useLotRowFormat} from './itemLotsList'

// Окно выбора партии FIFO номенклатуры строки операции (context - encodeLotPickContext): партии сначала новые, с остатком
// на складе строки (склад не выбран - остаток не показывается) и операцией-источником. Двойной щелчок или Enter по строке
// выбирает партию (pick - ее id). Кнопка «Создать партию» создает партию текущей операции для номенклатуры строки и сразу
// выбирает ее; у несохраненной операции кнопка недоступна (операция не сохраняется автоматически)
const props = defineProps<{ context: string }>()
const emit = defineEmits<{ pick: [id: string]; close: [] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const ctx = decodeLotPickContext(props.context)
const rowFormat = useLotRowFormat()
const lots = shallowRef<ItemLot[]>([])
const busy = ref(false)
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const tableEl = ref<HTMLElement | null>(null)
// Остаток показывается только по складу строки: без склада столбцы остатка пусты
const rows = computed(() => lots.value.map((l) => {
  const r = toItemLotRow(l, rowFormat())
  return ctx.locationId === '' ? {...r, quantity: '', amount: ''} : r
}))
const itemName = computed(() => lots.value[0]?.item?.name ?? '')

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
    if (selectedId.value === '') return
    e.preventDefault()
    emit('pick', selectedId.value)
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

async function createLot(): Promise<void> {
  if (busy.value || ctx.batchId === '') return
  busy.value = true
  error.value = ''
  try {
    const res = await itemLotService.createItemLot({batch_id: ctx.batchId, item_id: ctx.itemId})
    if (res.violations.length > 0 || !res.item_lot) {
      error.value = res.violations.map(violationText).join(' ')
      return
    }
    emit('pick', res.item_lot.id)
  } catch (err) {
    dialogs.showError(err)
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  try {
    lots.value = (await itemLotService.listItemLots(itemLotsOfItemRequest(ctx.itemId, ctx.locationId))).item_lots
    loaded.value = true
  } catch (err) {
    dialogs.showError(err)
    emit('close')
    return
  }
  selectedId.value = rows.value[0]?.id ?? ''
  await nextTick()
  tableEl.value?.focus()
})
</script>

<template>
  <!-- Клавиши диалога не доходят до окна под ним -->
  <BaseDialog :title="t('batches.lot.browse_title', {item: itemName})" :icon="WINDOW_ICONS.itemLots" resizable bounds-key="item_lot_pick"
              default-width="min(1000px, 90vw)" default-height="min(480px, 80vh)" @close="emit('close')" @keydown.stop>
    <div class="view">
      <p class="hint">{{ t('batches.lot.pick_hint') }}</p>
      <p v-if="ctx.locationId === ''" class="hint" data-test="no-location">{{ t('batches.lot.no_location_hint') }}</p>
      <div ref="tableEl" class="table-wrap grid-wrap" tabindex="0" data-test="lots-grid" @keydown="onTableKeydown">
        <table>
          <thead>
          <tr>
            <th class="num">{{ t('item_lots.column.id') }}</th>
            <th>{{ t('item_lots.column.date') }}</th>
            <th class="num">{{ t('item_lots.column.qty') }}</th>
            <th class="num">{{ t('item_lots.column.amount') }}</th>
            <th>{{ t('item_lots.column.operation') }}</th>
            <th class="num">{{ t('item_lots.column.batch') }}</th>
            <th>{{ t('item_lots.column.batch_date') }}</th>
            <th>{{ t('item_lots.column.notes') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="r in rows" :key="r.id" :class="{selected: r.id === selectedId}" :aria-selected="r.id === selectedId" :data-id="r.id"
              @click="selectedId = r.id" @dblclick="emit('pick', r.id)">
            <td class="num">{{ r.id }}</td>
            <td>{{ r.date }}</td>
            <td class="num">{{ r.quantity }}</td>
            <td class="num">{{ r.amount }}</td>
            <td>{{ r.operation }}</td>
            <td class="num">{{ r.batchId }}</td>
            <td>{{ r.batchDate }}</td>
            <td>{{ r.batchNotes }}</td>
          </tr>
          <tr v-if="loaded && rows.length === 0" class="empty">
            <td colspan="8">{{ t('item_lots.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
      <p v-if="error" class="general-error" role="alert" data-test="error">{{ error }}</p>
    </div>
    <template #footer>
      <button type="button" class="btn" data-test="create-lot" :disabled="busy || ctx.batchId === ''"
              :title="ctx.batchId === '' ? t('batches.lot.save_first') : t('batches.lot.create_hint')" @click="createLot">{{ t('batches.lot.create') }}</button>
      <span v-if="ctx.batchId === ''" class="hint" data-test="save-first">{{ t('batches.lot.save_first') }}</span>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.view { flex: 1; display: flex; flex-direction: column; gap: 8px; min-width: 560px; }
.hint { margin: 0; font-size: 12px; color: var(--text-disabled); }
.general-error { margin: 0; color: var(--danger); }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
table { border-collapse: collapse; min-width: 100%; }
th, td { padding: 3px 6px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
