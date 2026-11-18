<script setup lang="ts">
import {computed, useId} from 'vue'
import type {Counterparty} from '@/api/gen/counterparty'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {limitCounterpartyCode, useCounterpartyForm} from './counterpartyForm'

// Редактор контрагента: создание (counterparty не задан) или изменение; смена родителя переподчиняет узел вместе с поддеревом
const props = defineProps<{
  counterparty?: Counterparty
  items: readonly Counterparty[]
  // Родитель нового контрагента
  parentId?: string
  // Перечитать список контрагентов (после работы с окном справочника контрагентов)
  reloadItems?: () => Promise<void>
}>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useCounterpartyForm(props, () => props.items)
const {parent, code, name, fullCode, parentOptions, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника в режиме выбора; после него список перечитывается, выбранный контрагент подставляется в поле родителя
const browse = useBrowse()
const browseParent = (): Promise<void> => browse('counterparties', async () => void (await props.reloadItems?.()), form.selectParent)

const saveLabel = computed(() => `${tr('dialog.save')} (Ctrl+Enter)`)

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onCodeInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitCounterpartyCode(input.value)
  if (limited !== input.value) input.value = limited
  code.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="counterparty ? tr('dialog.counterparty_edit.title_edit') : tr('dialog.counterparty_edit.title_new')" resizable bounds-key="counterparty_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="counterparty-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('counterparties.field.parent')" :error="errors.parent">
        <PickerSelect :id="f.id" v-model="parent" state-key="counterparty" :options="parentOptions" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="parent" @browse="browseParent"/>
      </FormField>
      <FormField v-slot="f" :label="tr('counterparties.field.code')" :error="errors.code">
        <input :id="f.id" :value="code" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onCodeInput">
      </FormField>
      <FormField v-slot="f" :label="tr('counterparties.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('counterparties.field.full_code')">
        <input :id="f.id" :value="fullCode" type="text" readonly tabindex="-1" data-test="full-code">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveLabel">{{ saveLabel }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.counterparty-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
