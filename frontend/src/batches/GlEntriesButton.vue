<script setup lang="ts">
import {ref} from 'vue'
import DropdownPanel from '@/components/DropdownPanel.vue'
import {useI18n} from '@/i18n'
import BatchViewDialog from './BatchViewDialog.vue'
import {openBatch} from './openTab'

// Кнопка "Проводки ГК" документа: выпадающий список "Перейти" (вкладка проводок с выбором операции) и "Показать" (окно просмотра).
// batchId - id операции главной книги, созданной разноской ("0" и пусто - документ не разнесен); для неразнесенного документа кнопка недоступна.
// Атрибуты (data-test...) относятся к кнопке; пункты получают data-test "entries-go" и "entries-show"
defineOptions({inheritAttrs: false})
const props = defineProps<{ batchId: string; posted: boolean }>()

const {t} = useI18n()
const view = ref<string | null>(null)
const available = (): boolean => props.posted && props.batchId !== '' && props.batchId !== '0'
</script>

<template>
  <DropdownPanel v-bind="$attrs" :label="t('doc.entries')" :title="t('doc.entries_hint')" :disabled="!available()">
    <template #default="{close}">
      <button type="button" role="menuitem" class="menu-item" data-test="entries-go" @click="close(); openBatch(batchId)">{{ t('doc.entries_go') }}</button>
      <button type="button" role="menuitem" class="menu-item" data-test="entries-show" @click="close(false); view = batchId">{{ t('doc.entries_show') }}</button>
    </template>
  </DropdownPanel>
  <BatchViewDialog v-if="view !== null" :batch-id="view" @close="view = null"/>
</template>

<style scoped>
.menu-item { padding: 3px 12px; color: inherit; font: inherit; text-align: left; background: transparent; border: none; white-space: nowrap; cursor: pointer; }
.menu-item:hover:not(:disabled), .menu-item:focus { background: var(--hover); outline: none; }
</style>
