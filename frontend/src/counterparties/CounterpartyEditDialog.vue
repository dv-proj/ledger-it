<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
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
const {parent, code, name, incomeAccount, writeoffAccount, accountChoices, incomeHint, writeoffHint, fullCode, parentOptions, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника в режиме выбора; после него список перечитывается, выбранный контрагент подставляется в поле родителя
const browse = useBrowse()
const browseParent = (): Promise<void> => browse('counterparties', async () => void (await props.reloadItems?.()), form.selectParent)

const browseAccount = (apply: (id: string) => void): Promise<void> => browse('accounts', form.reloadAccounts, apply)
const browseIncome = (): Promise<void> => browseAccount((id) => void (incomeAccount.value = id))
const browseWriteoff = (): Promise<void> => browseAccount((id) => void (writeoffAccount.value = id))

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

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
      <FormField v-slot="f" :label="tr('counterparties.field.income_account')" :error="errors.incomeAccount" :hint="incomeHint">
        <PickerSelect :id="f.id" v-model="incomeAccount" :options="accountChoices" :empty-label="tr('counterparties.income_account.none')" :invalid="f.invalid" :described-by="f.describedBy" browsable data-test="income-account" @browse="browseIncome"/>
      </FormField>
      <FormField v-slot="f" :label="tr('counterparties.field.writeoff_account')" :error="errors.writeoffAccount" :hint="writeoffHint">
        <PickerSelect :id="f.id" v-model="writeoffAccount" :options="accountChoices" :empty-label="tr('counterparties.writeoff_account.none')" :invalid="f.invalid" :described-by="f.describedBy" browsable data-test="writeoff-account" @browse="browseWriteoff"/>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.counterparty-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
