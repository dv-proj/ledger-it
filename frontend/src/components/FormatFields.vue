<script setup lang="ts">
import {computed} from 'vue'
import ComboBox from '@/components/ComboBox.vue'
import FormField from '@/components/FormField.vue'
import {formatDate, formatDecimal, formatTime} from '@/format/datetime'
import {DATE_FORMATS, DECIMAL_SEPARATORS, TIME_FORMATS} from '@/format/presets'

// Общие поля диалогов создания БД и настроек: разделитель кодов счетов, форматы даты и времени,
// разделитель дробной части. Подсказки и примеры - только справочные, правила проверяет backend.
export interface FormatErrors {
  codeSeparator?: string
  dateFormat?: string
  timeFormat?: string
  decimalSeparator?: string
}

const props = defineProps<{
  // Подпись на нужном языке
  tr: (key: string, params?: Record<string, string | number>) => string
  errors: FormatErrors
}>()

const codeSeparator = defineModel<string>('codeSeparator', {required: true})
const dateFormat = defineModel<string>('dateFormat', {required: true})
const timeFormat = defineModel<string>('timeFormat', {required: true})
const decimalSeparator = defineModel<string>('decimalSeparator', {required: true})

const now = new Date()

const asOptions = (values: readonly string[]) => values.map((value) => ({value}))
const dateOptions = asOptions(DATE_FORMATS)
const timeOptions = asOptions(TIME_FORMATS)
const decimalOptions = asOptions(DECIMAL_SEPARATORS)

// Подсказка о токенах и пример текущего момента; пустой формат - без примера
function hint(key: string, example: string): string {
  const base = props.tr(key)
  return example ? `${base} ${props.tr('settings.example', {value: example})}` : base
}

const dateHint = computed(() => hint('settings.hint.date_format', formatDate(now, dateFormat.value)))
const timeHint = computed(() => hint('settings.hint.time_format', formatTime(now, timeFormat.value)))
const decimalExample = computed(() => (decimalSeparator.value ? formatDecimal(1234.5, 2, decimalSeparator.value) : ''))
const decimalHint = computed(() => (decimalExample.value ? props.tr('settings.example', {value: decimalExample.value}) : undefined))
</script>

<template>
  <FormField v-slot="f" :label="tr('settings.field.code_separator')" :error="errors.codeSeparator">
    <input :id="f.id" v-model="codeSeparator" type="text" maxlength="2" :aria-invalid="f.invalid"
           :aria-describedby="f.describedBy">
  </FormField>
  <FormField v-slot="f" :label="tr('settings.field.date_format')" :hint="dateHint" :error="errors.dateFormat">
    <ComboBox :id="f.id" v-model="dateFormat" :options="dateOptions" :maxlength="20" :invalid="f.invalid"
              :described-by="f.describedBy"/>
  </FormField>
  <FormField v-slot="f" :label="tr('settings.field.time_format')" :hint="timeHint" :error="errors.timeFormat">
    <ComboBox :id="f.id" v-model="timeFormat" :options="timeOptions" :maxlength="20" :invalid="f.invalid"
              :described-by="f.describedBy"/>
  </FormField>
  <FormField v-slot="f" :label="tr('settings.field.decimal_separator')" :hint="decimalHint" :error="errors.decimalSeparator">
    <ComboBox :id="f.id" v-model="decimalSeparator" :options="decimalOptions" :maxlength="2" :invalid="f.invalid"
              :described-by="f.describedBy"/>
  </FormField>
</template>
