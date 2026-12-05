<script setup lang="ts">
import {ref} from 'vue'
import {useI18n} from '@/i18n'
import {useSplit, VSPLIT_KEY, VSPLIT_MIN_PANE} from '@/items/useSplit'

// Список документов из двух частей: сверху (слот top) фильтр, кнопки и заголовки документов,
// снизу (слот lines) строки выбранного документа (у договоров - операции); граница между частями перетаскивается
const props = defineProps<{
  // запись высоты верхней части в state.json
  table: string
  // номер выбранного документа; пусто - ничего не выбрано
  selectedId: string
  // подписи, если нижняя часть показывает не строки документа
  splitterLabel?: string
  hint?: string
  title?: string
}>()

const {t} = useI18n()
const splitEl = ref<HTMLElement | null>(null)
const topPane = ref<HTMLElement | null>(null)
const SPLIT_HANDLE = 8
const split = useSplit(splitEl, topPane, SPLIT_HANDLE, {axis: 'y', table: props.table, key: VSPLIT_KEY, min: VSPLIT_MIN_PANE})
</script>

<template>
  <div ref="splitEl" class="split" :class="{dragging: split.dragging.value}">
    <section ref="topPane" class="part top" :style="split.leftStyle.value">
      <slot name="top"/>
    </section>

    <div class="splitter" data-test="splitter" role="separator" aria-orientation="horizontal" tabindex="0" :aria-label="splitterLabel ?? t('doc.splitter')"
         :aria-valuenow="split.left.value ?? undefined" @pointerdown="split.onPointerdown" @keydown="split.onKeydown"/>

    <section class="part bottom" data-test="lines">
      <p v-if="!selectedId" class="hint" data-test="lines-hint">{{ hint ?? t('doc.lines.hint') }}</p>
      <template v-else>
        <span class="caption" data-test="lines-title">{{ title ?? t('doc.lines.title', {id: selectedId}) }}</span>
        <slot name="lines"/>
      </template>
    </section>
  </div>
</template>

<style scoped>
.split { flex: 1; min-height: 0; display: flex; flex-direction: column; }
.split.dragging { user-select: none; cursor: row-resize; }
.part { display: flex; flex-direction: column; gap: 8px; min-height: 0; min-width: 0; }
.top { flex: 0 0 50%; }
.bottom { flex: 1 1 0; min-height: 160px; }
.splitter { flex: none; height: 8px; cursor: row-resize; touch-action: none; background: linear-gradient(var(--border), var(--border)) center / 100% 1px no-repeat; }
.splitter:hover, .splitter:focus-visible, .dragging .splitter { background-color: var(--hover); }
.caption { font-weight: 600; }
.hint { margin: 0; padding: 8px 0; color: var(--text-disabled); }
</style>
