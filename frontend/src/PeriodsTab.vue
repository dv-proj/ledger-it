<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {errorText, Period, periodApi} from './api'
import ClosePeriodDialog from './ClosePeriodDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import {formatDate, formatDateTime} from './format'
import Icon from './Icon.vue'
import {kindName, kinds} from './api/cache'
import PeriodDialog from './PeriodDialog.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'

// Вкладка «Периоды»: Period.List и действия Create, Generate, Close (с переоценкой валют), Reopen, Delete.
// Правила (подряд, без разрывов, закрытие по порядку, переоткрытие только последнего) проверяет API.
const props = defineProps<{ revision: number }>()

const items = ref<Period[]>([])
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const dialog = ref<'' | 'create' | 'generate' | 'close' | 'reopen' | 'delete'>('')

async function load() {
  error.value = ''
  try {
    await kinds('period_statuses').get()
    items.value = (await periodApi.list()).items
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, load)

const selected = computed(() => items.value.find(i => i.id === selectedId.value))
const remove = async () => { await periodApi.delete({id: selectedId.value}) }
const reopen = async () => { await periodApi.reopen({id: selectedId.value}) }

useHotkeys({
  Insert: () => { dialog.value = 'create' },
  Delete: () => { if (selected.value) dialog.value = 'delete' },
  F5: load,
})

async function reload() {
  dialog.value = ''
  await load()
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'create'"><Icon name="plus"/>{{ t('period.create') }}</button>
      <button @click="dialog = 'generate'">{{ t('period.generate') }}</button>
      <span class="sep"></span>
      <button :disabled="!selected" @click="dialog = 'close'"><Icon name="check"/>{{ t('period.close') }}</button>
      <button :disabled="!selected" @click="dialog = 'reopen'"><Icon name="undo"/>{{ t('period.reopen') }}</button>
      <button :disabled="!selected" title="Delete" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'periods'">
        <thead>
        <tr>
          <th data-col="from">{{ t('period.from') }}</th>
          <th data-col="to">{{ t('period.to') }}</th>
          <th data-col="status">{{ t('period.status') }}</th>
          <th data-col="closed">{{ t('period.closedAt') }}</th>
          <th data-col="note">{{ t('account.note') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="p in items" :key="p.id" :class="{selected: p.id === selectedId}" @click="selectedId = p.id">
          <td>{{ formatDate(p.date_from) }}</td>
          <td>{{ formatDate(p.date_to) }}</td>
          <td>{{ kindName('period_statuses', p.status) }}</td>
          <td class="muted">{{ formatDateTime(p.closed_at) }}</td>
          <td class="muted">{{ p.note }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <PeriodDialog v-if="dialog === 'create' || dialog === 'generate'" :mode="dialog" @close="dialog = ''" @saved="reload"/>
    <ClosePeriodDialog v-if="dialog === 'close' && selected" :period="selected" @close="reload" @done="load"/>
    <ConfirmDialog v-if="dialog === 'reopen' && selected" :title="t('period.reopen')" :action="reopen"
                   :message="t('period.reopenConfirm')" @close="dialog = ''" @done="reload"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('period.deleteConfirm')" @close="dialog = ''" @done="reload"/>
  </div>
</template>
