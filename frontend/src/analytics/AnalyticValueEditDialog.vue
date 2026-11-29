<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {analyticLabel} from './options'
import {limitAnalyticValueCode, useAnalyticValueForm} from './analyticValueForm'

// Редактор значения аналитики: создание (value не задано) или изменение; смена родителя переносит значение вместе с поддеревом
const props = defineProps<{
  analytic: Analytic
  value?: AnalyticValue
  // Значения той же аналитики (кандидаты в родители)
  items: readonly AnalyticValue[]
  parentId?: string
  // Перечитать значения (после работы с окном значений в режиме выбора)
  reloadItems?: () => Promise<void>
}>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useAnalyticValueForm(props, () => props.items)
const {parent, code, name, fullCode, parentOptions, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно значений этой же аналитики в режиме выбора
const browse = useBrowse()
const browseParent = (): Promise<void> => browse('analyticValues', async () => void (await props.reloadItems?.()), (id) => void (parent.value = id), props.analytic.id)

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onCodeInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitAnalyticValueCode(input.value)
  if (limited !== input.value) input.value = limited
  code.value = limited
}

const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="value ? tr('dialog.analytic_value_edit.title_edit') : tr('dialog.analytic_value_edit.title_new')" resizable bounds-key="analytic_value_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="analytic-value-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('analytic_values.field.analytic')">
        <input :id="f.id" :value="analyticLabel(analytic)" type="text" readonly tabindex="-1" data-test="analytic">
      </FormField>
      <FormField v-slot="f" :label="tr('analytic_values.field.parent')" :error="errors.parent">
        <PickerSelect :id="f.id" v-model="parent" state-key="analytic_value" :options="parentOptions" :empty-label="tr('analytic_values.parent.top')" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="parent" @browse="browseParent"/>
      </FormField>
      <FormField v-slot="f" :label="tr('analytic_values.field.code')" :error="errors.code">
        <input :id="f.id" :value="code" type="text" autocomplete="off" @input="onCodeInput" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('analytic_values.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('analytic_values.field.full_code')">
        <input :id="f.id" :value="fullCode" type="text" readonly tabindex="-1" data-test="full-code">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ tr('dialog.save') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.analytic-value-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
