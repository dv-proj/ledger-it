<script setup lang="ts">
import {computed, useId} from 'vue'

// Общая строка формы: подпись, поле (слот), подсказка и сообщение об ошибке; tooltip - всплывающее пояснение к строке
const props = defineProps<{ label: string; error?: string; hint?: string; tooltip?: string }>()

const id = useId()
const errorId = `${id}-error`
const hintId = `${id}-hint`
const describedBy = computed(() => [props.error ? errorId : '', props.hint ? hintId : ''].filter(Boolean).join(' ') || undefined)
</script>

<template>
  <div class="field" :class="{ invalid: !!error }" :title="tooltip">
    <label :for="id">{{ label }}</label>
    <div class="control">
      <slot :id="id" :invalid="!!error" :described-by="describedBy"/>
      <p v-if="hint" :id="hintId" class="hint">{{ hint }}</p>
      <p v-if="error" :id="errorId" class="error" role="alert">{{ error }}</p>
    </div>
  </div>
</template>

<style scoped>
.field { display: grid; grid-template-columns: 150px 1fr; gap: 8px; align-items: start; margin: 6px 0; }
label { padding-top: 3px; }
.control { min-width: 0; }
.hint, .error { margin: 2px 0 0; font-size: 12px; }
.hint { color: var(--text-disabled); }
.error { color: var(--danger); }
.field.invalid :slotted(input), .field.invalid :slotted(select) { border-color: var(--danger); }
</style>
