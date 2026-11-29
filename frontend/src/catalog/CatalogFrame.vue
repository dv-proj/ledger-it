<script setup lang="ts">
import {onMounted, ref} from 'vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {WINDOW_ICONS} from '@/icons/windows'
import OpenAsTabToggle from './OpenAsTabToggle.vue'
import type {RefKind} from './references'

// Рамка окна списка справочника: диалог (BaseDialog) или тело вкладки (asTab) с теми же слотами - содержимое и кнопки.
// reference - справочник для флажка «Открывать как вкладку»; в режиме выбора (pickMode) флажка нет: окно выбора всегда диалог.
// Иконка заголовка диалога берется по reference (во вкладке ее показывает заголовок вкладки).
// boundsKey, defaultWidth и defaultHeight относятся только к диалогу
const props = defineProps<{
  title: string
  boundsKey: string
  initialFocus: string
  defaultWidth: string
  defaultHeight: string
  reference?: RefKind
  pickMode?: boolean
  asTab?: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const showToggle = (): boolean => !!props.reference && !props.pickMode

const tabEl = ref<HTMLElement | null>(null)
// Во вкладке фокус сразу уходит на список
onMounted(() => tabEl.value?.querySelector<HTMLElement>(props.initialFocus)?.focus())
</script>

<template>
  <BaseDialog v-if="!asTab" :title="title" :icon="reference && WINDOW_ICONS[reference]" resizable :bounds-key="boundsKey" :initial-focus="initialFocus" :default-width="defaultWidth" :default-height="defaultHeight" @close="emit('close')">
    <slot/>
    <template #footer>
      <OpenAsTabToggle v-if="showToggle()" :reference="reference!"/>
      <slot name="footer"/>
    </template>
  </BaseDialog>
  <div v-else ref="tabEl" class="catalog-tab">
    <div class="catalog-tab-body">
      <slot/>
    </div>
    <footer class="catalog-tab-footer">
      <OpenAsTabToggle v-if="showToggle()" :reference="reference!"/>
      <slot name="footer"/>
    </footer>
  </div>
</template>

<style scoped>
.catalog-tab { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.catalog-tab-body { flex: 1; min-height: 0; overflow-y: auto; display: flex; flex-direction: column; padding: 14px 12px; }
.catalog-tab-footer { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; padding: 8px 12px; border-top: 1px solid var(--border); }
</style>
