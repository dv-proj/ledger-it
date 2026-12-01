<script setup lang="ts">
import {computed, onMounted, ref, useId} from 'vue'
import type {ItemLot} from '@/api/gen/itemlot'
import {PostedFilter} from '@/api/gen/batch'
import {batchService, itemLotService} from '@/api/rpc'
import {violationText} from '@/catalog/violationText'
import PickerSelect, {type PickerOption} from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {useShell} from '@/shell/store'

// Создание партии: непроведенная ручная операция главной книги и FIFO-номенклатура (только строка партии: проводок
// операции она не меняет). Правила проверяет backend, нарушения показываются в окне; при успехе окно закрывается
const props = defineProps<{ items: readonly PickerOption[]; itemId?: string }>()
const emit = defineEmits<{ close: []; created: [lot: ItemLot] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const shell = useShell()
const formId = useId()
const batchId = ref('')
const itemId = ref(props.items.some((o) => o.value === props.itemId) ? (props.itemId ?? '') : '')
const batchOptions = ref<PickerOption[]>([])
const loaded = ref(false)
const busy = ref(false)
const error = ref('')
const canCreate = computed(() => batchId.value !== '' && itemId.value !== '' && !busy.value)

// Непроведенные операции типа general, сначала новые (порядок сервера)
onMounted(async () => {
  try {
    const res = await batchService.listBatches({
      date_from: '0', date_to: '0', account_id: '0', analytic_set_id: '0', posted: PostedFilter.POSTED_FILTER_NO, operation_ids: ['general'], number: '',
    })
    batchOptions.value = res.batches.filter((b) => !b.posted && !b.is_auto).map((b) => ({value: b.id, label: `№${b.id} ${shell.formatDateTime(b.date_time)}`, detail: b.notes}))
    loaded.value = true
  } catch (err) {
    dialogs.showError(err)
    emit('close')
  }
})

async function onSubmit(): Promise<void> {
  if (!canCreate.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await itemLotService.createItemLot({batch_id: batchId.value, item_id: itemId.value})
    if (res.violations.length > 0 || !res.item_lot) {
      error.value = res.violations.map(violationText).join(' ')
      return
    }
    emit('created', res.item_lot)
  } catch (err) {
    dialogs.showError(err)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog :title="t('item_lots.create.title')" :icon="WINDOW_ICONS.itemLots" submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="lot-form" novalidate @submit.prevent="onSubmit">
      <p class="hint">{{ t('item_lots.create.hint') }}</p>
      <label>
        <span>{{ t('item_lots.create.batch') }}</span>
        <PickerSelect v-model="batchId" state-key="lot_batch" :options="batchOptions" :empty-label="t('picker.not_set')" data-test="batch"/>
      </label>
      <label>
        <span>{{ t('item_lots.create.item') }}</span>
        <PickerSelect v-model="itemId" state-key="lot_item" :options="items" :empty-label="t('picker.not_set')" data-test="item"/>
      </label>
      <p v-if="loaded && batchOptions.length === 0" class="hint" data-test="no-batches">{{ t('item_lots.create.no_batches') }}</p>
      <p v-if="error" class="general-error" role="alert" data-test="error">{{ error }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" data-test="create" :form="formId" :disabled="!canCreate" :title="hotkeyHint(t, 'item_lots.create.hint_submit', 'Ctrl+Enter')">{{ t('item_lots.create.submit') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.lot-form { display: flex; flex-direction: column; gap: 8px; min-width: 460px; }
label { display: flex; flex-direction: column; gap: 2px; }
.hint { margin: 0; font-size: 12px; color: var(--text-disabled); }
.general-error { margin: 0; color: var(--danger); }
</style>
