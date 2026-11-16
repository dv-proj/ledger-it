<script setup lang="ts">
import DateInput from './DateInput.vue'
import TimeInput from './TimeInput.vue'

// Дата и время рядом: два текста в форматах БД (v-model:date и v-model:time).
defineProps<{
  id?: string
  // Подпись для поля времени (у поля даты подпись берется из <label for=id>)
  ariaLabel?: string
  describedBy?: string
  invalid?: boolean
  disabled?: boolean
  readonly?: boolean
}>()
const date = defineModel<string>('date', {required: true})
const time = defineModel<string>('time', {required: true})
</script>

<template>
  <span class="moment">
    <DateInput :id="id" v-model="date" :described-by="describedBy" :invalid="invalid" :disabled="disabled" :readonly="readonly"/>
    <TimeInput v-model="time" :aria-label="ariaLabel" :described-by="describedBy" :invalid="invalid" :disabled="disabled" :readonly="readonly"/>
  </span>
</template>

<style scoped>
.moment { display: flex; gap: 8px; }
.moment > * { flex: 0 1 150px; min-width: 0; }
</style>
