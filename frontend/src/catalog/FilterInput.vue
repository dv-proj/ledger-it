<script setup lang="ts">
// Поле быстрого фильтра окна справочника: стрелки вверх/вниз двигают выбор в списке (move), Enter выбирает строку (enter);
// Tab уходит в список
const text = defineModel<string>({required: true})
defineProps<{ placeholder: string }>()
const emit = defineEmits<{ move: [step: number]; enter: [] }>()

function onKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    emit('move', e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    emit('enter')
  }
}
</script>

<template>
  <input v-model="text" type="text" class="filter-input" data-test="filter" autocomplete="off"
         :placeholder="placeholder" :aria-label="placeholder" @keydown="onKeydown">
</template>
