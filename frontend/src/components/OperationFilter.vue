<script setup lang="ts">
import {computed} from 'vue'
import DropdownPanel from '@/components/DropdownPanel.vue'
import {useI18n} from '@/i18n'

// Фильтр по типу документа (операции): выпадающий список с флажками, множественный выбор; пусто - любой тип.
// Атрибуты (data-test...) относятся к кнопке списка; флажки получают data-test "operation-<id>"
defineOptions({inheritAttrs: false})
const props = defineProps<{ modelValue: string[]; operations: readonly { id: string; label: string }[] }>()
const emit = defineEmits<{ 'update:modelValue': [value: string[]] }>()

const {t} = useI18n()

const selected = computed<string[]>({
  get: () => props.modelValue,
  set: (value) => emit('update:modelValue', value),
})

// Подпись кнопки: выбранные типы через запятую; пусто - любой
const text = computed(() => {
  const ids = props.modelValue
  if (ids.length === 0) return t('doc.filter.operation_any')
  return props.operations.filter((o) => ids.includes(o.id)).map((o) => o.label).join(', ') || ids.join(', ')
})
</script>

<template>
  <div class="field">
    <span>{{ t('doc.filter.operation') }}</span>
    <DropdownPanel v-bind="$attrs" :label="text" class="operation-filter">
      <label v-for="o in operations" :key="o.id" class="check" role="menuitemcheckbox">
        <input v-model="selected" type="checkbox" :value="o.id" :data-test="`operation-${o.id}`">{{ o.label }}
      </label>
    </DropdownPanel>
  </div>
</template>

<style scoped>
.field { display: flex; flex-direction: column; gap: 2px; }
.operation-filter { min-width: 160px; }
.check { display: flex; align-items: center; gap: 6px; padding: 2px 10px; white-space: nowrap; }
</style>
