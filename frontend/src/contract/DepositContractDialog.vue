<script setup lang="ts">
import type {Contract} from '@/api/gen/contract'
import {computed} from 'vue'
import AmountInput from '@/components/AmountInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {RATE_DIGITS} from './rate'
import ContractDialogFrame from './ContractDialogFrame.vue'
import {DEPOSIT_KIND, useContractForm} from './contractForm'
import {useContractKindDialog} from './contractKindDialog'

// Диалог договора вклада: параметры вклада на основной вкладке, начальный взнос - только у нового договора
const props = withDefaults(defineProps<{ contract?: Contract }>(), {contract: undefined})
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const form = useContractForm(props.contract, DEPOSIT_KIND)
const {noneLabel, browseAccount, shell} = useContractKindDialog(form)
const depositLockedHint = computed(() => (form.locked.value && !form.termsLocked.value ? form.tr('contract.deposit.hint.locked') : undefined))
const setDepositAccount = (id: string): void => void (form.depositAccount.value = id)
const setInterestAccount = (id: string): void => void (form.interestAccount.value = id)
const setPayoutAccount = (id: string): void => void (form.payoutAccount.value = id)
const setStartAccount = (id: string): void => void (form.startAccount.value = id)
</script>

<template>
  <ContractDialogFrame :form="form" bounds-key="contract_edit_deposit" @close="emit('close')" @saved="emit('saved', $event)" @amend="emit('amend')">
    <template #main>
      <fieldset class="block" data-test="deposit-block">
        <legend>{{ form.tr('contract.deposit.title') }}</legend>
        <FormField v-slot="f" :label="form.tr('contract.deposit.field.rate')" :error="form.errors.value.rate">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.rate.value" :digits="RATE_DIGITS" :separator="shell.decimalSeparator.value" :disabled="form.termsLocked.value" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="rate"/>
            <span class="mark">%</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.deposit.field.capitalization')">
          <input :id="f.id" v-model="form.capitalization.value" type="checkbox" class="check" :disabled="form.termsLocked.value" data-test="capitalization">
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.deposit.field.deposit_account')" :error="form.errors.value.deposit_account" :hint="depositLockedHint">
          <PickerSelect :id="f.id" v-model="form.depositAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.locked.value || form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="deposit-account" @browse="browseAccount(setDepositAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.deposit.field.interest_account')" :error="form.errors.value.interest_account">
          <PickerSelect :id="f.id" v-model="form.interestAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="interest-account" @browse="browseAccount(setInterestAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.deposit.field.payout_account')" :error="form.errors.value.payout_account" :hint="form.tr('contract.deposit.hint.payout_account')">
          <PickerSelect :id="f.id" v-model="form.payoutAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="payout-account" @browse="browseAccount(setPayoutAccount)"/>
        </FormField>
        <template v-if="form.canStart.value">
          <FormField v-slot="f" :label="form.tr('contract.deposit.field.start_amount')" :error="form.errors.value.start_amount">
            <div class="with-mark">
              <AmountInput :id="f.id" v-model="form.startAmount.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :invalid="f.invalid"
                           :aria-describedby="f.describedBy" data-test="start-amount"/>
              <span class="mark" data-test="start-amount-mark">{{ form.currencyMark.value }}</span>
            </div>
          </FormField>
          <FormField v-slot="f" :label="form.tr('contract.deposit.field.start_account')" :error="form.errors.value.start_account">
            <PickerSelect :id="f.id" v-model="form.startAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable
                          :invalid="f.invalid" :described-by="f.describedBy" data-test="start-account" @browse="browseAccount(setStartAccount)"/>
          </FormField>
          <FormField v-slot="f" :label="form.tr('contract.deposit.field.start_open')" :hint="form.tr('contract.deposit.hint.start_open')">
            <input :id="f.id" v-model="form.startOpen.value" type="checkbox" class="check" :aria-describedby="f.describedBy" data-test="start-open">
          </FormField>
        </template>
      </fieldset>
    </template>
  </ContractDialogFrame>
</template>

<style scoped src="./contractKindDialog.css"></style>
