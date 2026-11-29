<script setup lang="ts">
import {useId} from 'vue'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {useBrowse} from '@/catalog/browse'
import PickerSelect from '@/components/PickerSelect.vue'
import {useShell} from '@/shell/store'
import {valueChoices} from './options'

// Поля выбора значений: по PickerSelect на каждую аналитику в переданном порядке (приоритет); пустое значение - аналитика не задана.
// Кнопка "..." открывает окно значений этой аналитики в режиме выбора; после него варианты перечитываются (reload)
const props = defineProps<{
  analytics: readonly Analytic[]
  valuesOf: (analyticId: string) => readonly AnalyticValue[]
  emptyLabel: string
  reload: () => Promise<void> | void
}>()
const chosen = defineModel<Record<string, string>>({required: true})

const shell = useShell()
const baseId = useId()
const fieldId = (a: Analytic): string => `${baseId}-${a.id}`
const set = (analyticId: string, valueId: string): void => {
  chosen.value = {...chosen.value, [analyticId]: valueId}
}

const browse = useBrowse()
const browseValue = (analyticId: string): Promise<void> => browse('analyticValues', props.reload, (id) => set(analyticId, id), analyticId)
</script>

<template>
  <div class="analytic-pickers">
    <template v-for="a in analytics" :key="a.id">
      <label :for="fieldId(a)" :title="a.name">{{ a.name || a.code }}</label>
      <PickerSelect :id="fieldId(a)" :model-value="chosen[a.id] ?? ''" state-key="analytic_value" :options="valueChoices(valuesOf(a.id), shell.codeSeparator.value)" :empty-label="emptyLabel" browsable
                    :data-test="`analytic-${a.id}`" @update:model-value="set(a.id, $event)" @browse="browseValue(a.id)"/>
    </template>
  </div>
</template>

<style scoped>
.analytic-pickers { display: grid; grid-template-columns: max-content minmax(200px, 1fr); gap: 6px 8px; align-items: center; }
label { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 220px; }
</style>
