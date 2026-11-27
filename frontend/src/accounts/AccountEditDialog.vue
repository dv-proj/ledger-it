<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import type {Account} from '@/api/gen/account'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {limitAccountCode, useAccountForm} from './accountForm'

// Редактор счета: создание (account не задан) или изменение; смена родителя переподчиняет счет вместе с поддеревом
const props = defineProps<{
  account?: Account
  accounts: readonly Account[]
  // Начальные значения нового счета
  parentId?: string
  currencyId?: string
  kindId?: string
}>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useAccountForm(props, () => props.accounts)
const {parent, code, name, currency, kindField, counterpartyField, counterpartyOptions, moneyField, moneyOptions, defaultCounterpartyField, defaultCounterpartyChoices, defaultCounterpartyHint, counterpartyYesLocked, kind, kindName, kinds, parentOptions, currencyOptions, currencyLocked, tradingLocked, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника в режиме выбора; после него списки перечитываются, выбранная запись подставляется в поле
const browse = useBrowse()
const browseCurrency = (): Promise<void> => browse('currencies', form.loadCurrencies, (id) => (currency.value = id))
// Счета приходят через props: перечитывать нечего
const browseParent = (): Promise<void> => browse('accounts', () => undefined, form.selectParent)
const browseCounterparty = (): Promise<void> => browse('counterparties', form.loadCounterparties, form.selectCounterparty)

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const currencyHint = computed(() => (currencyLocked.value ? tr('accounts.hint.currency_locked') : undefined))
const tradingHint = computed(() => (tradingLocked.value ? tr('accounts.hint.trading_locked') : undefined))
const counterpartyHint = computed(() => (counterpartyYesLocked.value ? tr('accounts.hint.counterparty_trading') : undefined))
const kindHint = computed(() => (kind.value.editable ? undefined : tr('accounts.hint.kind_inherited')))

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onCodeInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitAccountCode(input.value)
  if (limited !== input.value) input.value = limited
  code.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}

onMounted(() => void Promise.all([form.loadCurrencies(), form.loadCounterparties()]))
</script>

<template>
  <BaseDialog :title="account ? tr('dialog.account_edit.title_edit') : tr('dialog.account_edit.title_new')" resizable bounds-key="account_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="account-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('accounts.field.parent')" :error="errors.parent" :hint="tradingHint">
        <PickerSelect v-if="!tradingLocked" :id="f.id" v-model="parent" state-key="account" :options="parentOptions" browsable :invalid="f.invalid" :described-by="f.describedBy"
                      data-test="parent" @browse="browseParent"/>
        <input v-else :id="f.id" :value="parent" type="text" disabled :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.code')" :error="errors.code" :hint="tradingHint">
        <input :id="f.id" :value="code" type="text" autocomplete="off" :disabled="tradingLocked"
               :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onCodeInput">
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.currency')" :error="errors.currency" :hint="currencyHint">
        <PickerSelect v-if="!currencyLocked" :id="f.id" v-model="currency" state-key="currency" :options="currencyOptions" browsable :invalid="f.invalid" :described-by="f.describedBy"
                      data-test="currency" @browse="browseCurrency"/>
        <input v-else :id="f.id" :value="currency" type="text" disabled :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.kind')" :error="errors.kind" :hint="kindHint">
        <select v-if="kind.editable" :id="f.id" v-model="kindField" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="k in kinds" :key="k.id" :value="k.id">{{ k.name }}</option>
        </select>
        <input v-else :id="f.id" :value="kindName" type="text" disabled :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.counterparty_required')" :error="errors.counterparty" :hint="counterpartyHint">
        <select :id="f.id" v-model.number="counterpartyField" data-test="counterparty-required" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="o in counterpartyOptions" :key="o.value" :value="o.value" :disabled="o.disabled">{{ o.label }}</option>
        </select>
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.default_counterparty')" :error="errors.defaultCounterparty" :hint="defaultCounterpartyHint">
        <PickerSelect :id="f.id" v-model="defaultCounterpartyField" state-key="counterparty" :options="defaultCounterpartyChoices" :empty-label="tr('picker.not_set')" browsable data-test="default-counterparty"
                      :invalid="f.invalid" :described-by="f.describedBy" @browse="browseCounterparty"/>
      </FormField>
      <FormField v-slot="f" :label="tr('accounts.field.money_account')" :error="errors.moneyAccount" :hint="tr('accounts.hint.money_account')">
        <select :id="f.id" v-model.number="moneyField" data-test="money-account" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="o in moneyOptions" :key="o.value" :value="o.value" :disabled="o.disabled">{{ o.label }}</option>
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
.account-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
