<script setup lang="ts">
import {useI18n} from '@/i18n'

// Поле фильтра списка документов "Номер": частичное совпадение, сервер ищет подстроку номера.
// Атрибуты (data-test...) относятся к полю ввода
defineOptions({inheritAttrs: false})
defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const {t} = useI18n()
</script>

<template>
  <label class="number-filter">
    <span>{{ t('doc.number') }}</span>
    <input v-bind="$attrs" type="text" inputmode="numeric" autocomplete="off" data-test="number-filter" :value="modelValue"
           @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)">
  </label>
</template>

<style scoped>
.number-filter { display: flex; flex-direction: column; gap: 2px; }
.number-filter input { width: 90px; }
</style>
