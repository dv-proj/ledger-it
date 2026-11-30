<script setup lang="ts">
// Ячейка сетки документа: значение (поле ввода или текст из слота) и знак валюты справа от него
defineProps<{ mark: string }>()
</script>

<template>
  <span class="cell-mark">
    <span class="value"><slot/></span>
    <span class="mark" data-test="cell-mark">{{ mark }}</span>
  </span>
</template>

<style scoped>
.cell-mark { display: flex; align-items: baseline; gap: 4px; }
.value { flex: 1; min-width: 0; text-align: right; }
.mark { min-width: 2em; white-space: nowrap; color: var(--text-disabled); }
</style>
