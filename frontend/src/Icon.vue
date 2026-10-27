<script lang="ts" setup>
// Иконки панелей инструментов (контурные, 24×24, цвет — currentColor).
defineProps<{ name: 'info' | 'plus' | 'edit' | 'trash' | 'move' | 'up' | 'down' | 'check' | 'undo', size?: number }>()

const paths: Record<string, string[]> = {
  info: ['M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z', 'M12 16v-5', 'M12 8h.01'],
  plus: ['M12 5v14', 'M5 12h14'],
  edit: ['M4 20h4L19 9l-4-4L4 16v4z', 'M14 6l4 4'],
  trash: ['M4 7h16', 'M9 7V4h6v3', 'M6 7l1 13h10l1-13', 'M10 11v6', 'M14 11v6'],
  move: ['M5 4v8a3 3 0 0 0 3 3h11', 'M15 11l4 4-4 4'],
  up: ['M12 19V5', 'M6 11l6-6 6 6'],
  down: ['M12 5v14', 'M6 13l6 6 6-6'],
  check: ['M5 12l5 5L20 7'],
  undo: ['M9 14L4 9l5-5', 'M4 9h10a6 6 0 0 1 0 12h-3'],
}
</script>

<template>
  <svg :width="size ?? 18" :height="size ?? 18" viewBox="0 0 24 24" fill="none" stroke="currentColor"
       stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path v-for="d in paths[name]" :key="d" :d="d"/>
  </svg>
</template>
