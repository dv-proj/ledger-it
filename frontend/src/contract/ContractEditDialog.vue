<script setup lang="ts">
import {computed, useId} from 'vue'
import type {Contract} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import DateInput from '@/components/DateInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useContractForm} from './contractForm'

// Редактор договора: создание (contract не задан) или изменение; у договора с операциями вид и валюта закрыты
const props = defineProps<{ contract?: Contract }>()
// saved - id договора после сохранения (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useContractForm(props.contract)
const {counterparty, kind, currency, dateStart, dateEnd, note, locked, busy, errors, generalError, tr} = form
const formId = useId()
const browse = useBrowse()

const title = computed(() => tr(props.contract ? 'dialog.contract_edit.title_edit' : 'dialog.contract_edit.title_new'))
const saveLabel = computed(() => `${tr('dialog.save')} (Ctrl+Enter)`)
const noneLabel = computed(() => tr('picker.not_set'))
const lockedHint = computed(() => (locked.value ? tr('contract.hint.locked') : undefined))

const browseCounterparty = (): Promise<void> => browse('counterparties', form.loadCounterparties, (id) => (counterparty.value = id))
const browseCurrency = (): Promise<void> => browse('currencies', form.loadCurrencies, (id) => (currency.value = id))

form.loadAll()

async function onSubmit(): Promise<void> {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="contract_edit" submit-on-ctrl-enter default-width="min(640px, 90vw)" @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="contract-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('contract.field.counterparty')" :error="errors.counterparty">
        <PickerSelect :id="f.id" v-model="counterparty" state-key="counterparty" :options="form.counterpartyChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="counterparty" @browse="browseCounterparty"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.kind')" :error="errors.kind" :hint="lockedHint">
        <select :id="f.id" v-model="kind" :disabled="locked" data-test="kind" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="k in form.kindChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
        </select>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.currency')" :error="errors.currency">
        <PickerSelect :id="f.id" v-model="currency" state-key="currency" :options="form.currencyChoices.value" :empty-label="noneLabel" browsable :disabled="locked"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="currency" @browse="browseCurrency"/>
      </FormField>
      <FormField :label="tr('contract.field.state')">
        <span data-test="state">{{ form.stateLabel.value }}</span>
      </FormField>
        <FormField v-slot="f" :label="tr('contract.field.date_start')" :error="errors.date_start">
          <DateInput :id="f.id" v-model="dateStart" clearable :invalid="f.invalid" :described-by="f.describedBy" data-test="date-start"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.field.date_end')" :error="errors.date_end">
          <DateInput :id="f.id" v-model="dateEnd" clearable :invalid="f.invalid" :described-by="f.describedBy" data-test="date-end"/>
        </FormField>
      <FormField v-slot="f" :label="tr('contract.field.note')">
        <input :id="f.id" v-model="note" type="text" autocomplete="off" data-test="note">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveLabel">{{ saveLabel }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.contract-form { min-width: 520px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
