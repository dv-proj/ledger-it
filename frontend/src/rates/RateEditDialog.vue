<script setup lang="ts">
import {currencyOption} from '@/format/refs'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Currency} from '@/api/gen/common'
import type {ExchangeRate} from '@/api/gen/exchangerate'
import AmountInput from '@/components/AmountInput.vue'
import {useBrowse} from '@/catalog/browse'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useShell} from '@/shell/store'
import {useRateForm} from './rateForm'

// Редактор курса: создание (rate не задан) или изменение выбранного курса
// reloadCurrencies - обновить список currencies после работы с окном справочника валют (кнопка "...")
const props = defineProps<{ rate?: ExchangeRate; currencies: readonly Currency[]; reloadCurrencies?: () => Promise<void> }>()
const emit = defineEmits<{ close: []; saved: [rate: ExchangeRate] }>()

const shell = useShell()
const form = useRateForm(props.rate, () => props.currencies)
const {dateTime, fromCurrency, toCurrency, fromAmount, toAmount, fromDigits, toDigits, preview, busy, errors, generalError, tr} = form
const formId = useId()
const currencyOptions = computed(() => props.currencies.map(currencyOption))

// Кнопка "...": окно справочника валют в режиме выбора; после него список перечитывается, выбранная валюта подставляется в поле
const browse = useBrowse()
const reload = async (): Promise<void> => void (await props.reloadCurrencies?.())
const browseFrom = (): Promise<void> => browse('currencies', reload, (id) => (fromCurrency.value = id))
const browseTo = (): Promise<void> => browse('currencies', reload, (id) => (toCurrency.value = id))

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="rate ? tr('dialog.rate_edit.title_edit') : tr('dialog.rate_edit.title_new')" resizable bounds-key="rate_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="rate-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('rates.field.date_time')" :error="errors.dateTime">
        <DateTimeField v-model="dateTime" :id="f.id" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                       :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('rates.field.date_time')"/>
      </FormField>
      <FormField v-slot="f" :label="tr('rates.field.from_currency')" :error="errors.fromCurrency">
        <PickerSelect :id="f.id" v-model="fromCurrency" state-key="currency" :options="currencyOptions" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="from-currency" @browse="browseFrom"/>
      </FormField>
      <FormField v-slot="f" :label="tr('rates.field.from_amount')" :error="errors.fromAmount">
        <AmountInput :id="f.id" v-model="fromAmount" :digits="fromDigits" :separator="shell.decimalSeparator.value"
                     :invalid="f.invalid" :aria-describedby="f.describedBy"/>
      </FormField>
      <FormField v-slot="f" :label="tr('rates.field.to_currency')" :error="errors.toCurrency">
        <PickerSelect :id="f.id" v-model="toCurrency" state-key="currency" :options="currencyOptions" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="to-currency" @browse="browseTo"/>
      </FormField>
      <FormField v-slot="f" :label="tr('rates.field.to_amount')" :error="errors.toAmount">
        <AmountInput :id="f.id" v-model="toAmount" :digits="toDigits" :separator="shell.decimalSeparator.value"
                     :invalid="f.invalid" :aria-describedby="f.describedBy"/>
      </FormField>
      <FormField v-slot="f" :label="tr('rates.field.preview')">
        <output :id="f.id" class="preview">{{ preview }}</output>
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
.rate-form { min-width: 420px; }
.preview { display: block; min-height: 1.4em; padding-top: 3px; font-variant-numeric: tabular-nums; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
