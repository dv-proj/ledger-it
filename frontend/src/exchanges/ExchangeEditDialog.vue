<script setup lang="ts">
import {computed, nextTick, ref, useId} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Exchange} from '@/api/gen/exchange'
import AccountEditDialog from '@/accounts/AccountEditDialog.vue'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useShell} from '@/shell/store'
import {useExchangeForm} from './exchangeForm'

// Редактор обмена валюты: создание (exchange не задан) или изменение неразнесенного обмена
// reloadCounterparties - перечитать список counterparties после работы с окном справочника (кнопка "...")
// reloadAccounts - перечитать список счетов после создания счета кнопкой "+"
const props = withDefaults(defineProps<{ exchange?: Exchange; accounts: readonly Account[]; counterparties?: readonly Counterparty[]; reloadCounterparties?: () => Promise<void>; reloadAccounts?: () => Promise<void> }>(),
  {exchange: undefined, counterparties: () => [], reloadCounterparties: undefined, reloadAccounts: undefined})
// saved - id обмена после сохранения (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useExchangeForm(props.exchange, () => props.accounts, () => props.counterparties)
const {dateTime, counterparty, note, fromAccount, toAccount, fromAmount, toAmount, fromDigits, toDigits, fromMark, toMark, fromCurrency, toCurrency, busy, errors, generalErrors, tr} = form
const formId = useId()
const saveLabel = computed(() => `${tr('dialog.save')} (Ctrl+Enter)`)
const postLabel = computed(() => `${tr('dialog.exchange_edit.save_and_post')} (Ctrl+Shift+Enter)`)

// Кнопка "...": окно справочника контрагентов в режиме выбора
const browse = useBrowse()
const browseCounterparty = (): Promise<void> =>
  browse('counterparties', async () => void (await props.reloadCounterparties?.()), (id) => (counterparty.value = form.counterpartyCodeOf(id)))

// Кнопка "+" у поля счета: редактор счета поверх обмена; после создания список счетов перечитывается и новый счет подставляется в поле
const accountEditor = ref<'from' | 'to' | null>(null)
async function onAccountCreated(id: string): Promise<void> {
  const side = accountEditor.value
  accountEditor.value = null
  await props.reloadAccounts?.()
  // перечитанные данные доходят до computed формы после перерисовки
  await nextTick()
  const code = form.accountCodeOf(id)
  if (side && code !== '') (side === 'from' ? fromAccount : toAccount).value = code
}

async function onSubmit(): Promise<void> {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненного обмена
async function onSubmitAndPost(): Promise<void> {
  if (busy.value) return
  const r = await form.submitAndPost()
  if (r.id) emit('saved', r.id)
  if (r.posted) emit('close')
}
</script>

<template>
  <BaseDialog :title="form.current.value ? tr('dialog.exchange_edit.title_edit') : tr('dialog.exchange_edit.title_new')" resizable bounds-key="exchange_edit"
              submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost">
    <form :id="formId" class="exchange-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('exchanges.field.date_time')" :error="errors.dateTime">
        <DateTimeField v-model="dateTime" :id="f.id" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                       :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('exchanges.field.date_time')"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.counterparty')" :error="errors.counterparty">
        <PickerSelect :id="f.id" v-model="counterparty" state-key="counterparty" :options="form.counterpartyChoices.value" :empty-label="tr('picker.not_set')" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="counterparty" @browse="browseCounterparty"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.from_account')" :error="errors.fromAccount">
        <PickerSelect :id="f.id" v-model="fromAccount" state-key="account" :options="form.accountChoices.value" :empty-label="tr('picker.not_set')" addable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="from-account" @add="accountEditor = 'from'"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.from_amount')" :error="errors.fromAmount">
        <span class="amount-row">
          <AmountInput :id="f.id" v-model="fromAmount" :digits="fromDigits" :separator="shell.decimalSeparator.value" :disabled="!fromCurrency"
                       :invalid="f.invalid" :aria-describedby="f.describedBy" data-test="from-amount"/>
          <span class="mark" data-test="from-mark">{{ fromMark }}</span>
        </span>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.to_account')" :error="errors.toAccount">
        <PickerSelect :id="f.id" v-model="toAccount" state-key="account" :options="form.accountChoices.value" :empty-label="tr('picker.not_set')" addable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="to-account" @add="accountEditor = 'to'"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.to_amount')" :error="errors.toAmount">
        <span class="amount-row">
          <AmountInput :id="f.id" v-model="toAmount" :digits="toDigits" :separator="shell.decimalSeparator.value" :disabled="!toCurrency"
                       :invalid="f.invalid" :aria-describedby="f.describedBy" data-test="to-amount"/>
          <span class="mark" data-test="to-mark">{{ toMark }}</span>
        </span>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.note')">
        <input :id="f.id" v-model="note" type="text" autocomplete="off" data-test="note">
      </FormField>
      <ul v-if="generalErrors.length > 0" class="general-error" role="alert" data-test="general-errors">
        <li v-for="(m, i) in generalErrors" :key="i">{{ m }}</li>
      </ul>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveLabel">{{ saveLabel }}</button>
      <button type="button" class="btn" data-test="save-and-post" :disabled="busy" :title="postLabel" @click="onSubmitAndPost">{{ postLabel }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
  <AccountEditDialog v-if="accountEditor" :accounts="accounts" @close="accountEditor = null" @saved="onAccountCreated"/>
</template>

<style scoped>
.exchange-form { min-width: 460px; }
.amount-row { display: flex; align-items: center; gap: 8px; }
.amount-row .mark { min-width: 3em; white-space: nowrap; }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
