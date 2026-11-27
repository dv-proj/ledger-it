<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import type {CurrencyRow} from '@/api/gen/currency'
import ComboBox from '@/components/ComboBox.vue'
import FormField from '@/components/FormField.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {CURRENCY_ID_MAX, DENOMS, limitCurrencyId, useCurrencyForm} from './currencyForm'

// Редактор валюты: создание (row не задан) или изменение выбранной валюты
const props = defineProps<{ row?: CurrencyRow }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useCurrencyForm(props.row)
const {id, standard, loadStandard, symbol, name, denom, locked, busy, errors, generalError, tr} = form
const formId = useId()
const idOptions = computed(() => standard.value.map((c) => ({value: c.id, label: c.name})))

onMounted(() => void loadStandard())

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const lockedHint = computed(() => (locked.value ? tr('currencies.hint.locked') : undefined))

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onIdInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitCurrencyId(input.value)
  if (limited !== input.value) input.value = limited
  id.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="row ? tr('dialog.currency_edit.title_edit') : tr('dialog.currency_edit.title_new')" resizable bounds-key="currency_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="currency-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('currencies.field.code')" :error="errors.id" :hint="lockedHint">
        <ComboBox v-if="!row" :id="f.id" v-model="id" :options="idOptions" :maxlength="CURRENCY_ID_MAX" :invalid="f.invalid"
                  :described-by="f.describedBy"/>
        <input v-else :id="f.id" :value="id" type="text" autocomplete="off" :maxlength="CURRENCY_ID_MAX" :disabled="locked"
               :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onIdInput">
      </FormField>
      <FormField v-slot="f" :label="tr('currencies.field.symbol')" :error="errors.symbol">
        <input :id="f.id" v-model="symbol" type="text" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('currencies.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('currencies.field.precision')" :error="errors.denom" :hint="lockedHint">
        <select :id="f.id" v-model.number="denom" :disabled="locked" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="d in DENOMS" :key="d" :value="d">{{ d }}</option>
        </select>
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
.currency-form { min-width: 420px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
