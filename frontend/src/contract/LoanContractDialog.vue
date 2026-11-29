<script setup lang="ts">
import type {Contract} from '@/api/gen/contract'
import AmountInput from '@/components/AmountInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {RATE_DIGITS} from './rate'
import ContractDialogFrame from './ContractDialogFrame.vue'
import {LOAN_KIND, useContractForm} from './contractForm'
import {useContractKindDialog} from './contractKindDialog'

// Диалог кредитного договора: параметры кредита на основной вкладке
const props = withDefaults(defineProps<{ contract?: Contract }>(), {contract: undefined})
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const form = useContractForm(props.contract, LOAN_KIND)
const {noneLabel, browseAccount, shell} = useContractKindDialog(form)
const setLoanAccount = (id: string): void => void (form.loanAccount.value = id)
const setInterestAccount = (id: string): void => void (form.interestAccount.value = id)
const setPaymentAccount = (id: string): void => void (form.paymentAccount.value = id)
</script>

<template>
  <ContractDialogFrame :form="form" bounds-key="contract_edit_loan" @close="emit('close')" @saved="emit('saved', $event)" @amend="emit('amend')">
    <template #main>
      <fieldset class="block" data-test="loan-block">
        <legend>{{ form.tr('contract.loan.title') }}</legend>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.rate')" :error="form.errors.value.rate">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.rate.value" :digits="RATE_DIGITS" :separator="shell.decimalSeparator.value" :disabled="form.termsLocked.value" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="loan-rate"/>
            <span class="mark">%</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.revolving')" :hint="form.tr('contract.loan.hint.revolving')">
          <input :id="f.id" v-model="form.revolving.value" type="checkbox" class="check" :disabled="form.termsLocked.value" :aria-describedby="f.describedBy" data-test="loan-revolving">
        </FormField>
        <FormField v-slot="f" :label="form.tr(form.revolving.value ? 'contract.loan.field.limit' : 'contract.loan.field.amount')" :error="form.errors.value.amount">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.amount.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :disabled="form.termsLocked.value" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="loan-amount"/>
            <span class="mark" data-test="loan-amount-mark">{{ form.currencyMark.value }}</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.payments_count')" :error="form.errors.value.payments_count">
          <input :id="f.id" :value="form.paymentsCount.value" type="number" min="1" step="1" class="count" :disabled="form.termsLocked.value" :aria-invalid="f.invalid || undefined"
                 :aria-describedby="f.describedBy" data-test="payments-count" @input="form.paymentsCount.value = ($event.target as HTMLInputElement).value">
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.repayment_kind')" :error="form.errors.value.repayment_kind">
          <select :id="f.id" v-model="form.repaymentKind.value" :disabled="form.termsLocked.value" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" data-test="repayment-kind">
            <option value="">{{ noneLabel }}</option>
            <option v-for="k in form.repaymentKindChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
          </select>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.loan_account')" :error="form.errors.value.loan_account" :hint="form.tr('contract.loan.hint.loan_account')">
          <PickerSelect :id="f.id" v-model="form.loanAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.locked.value || form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="loan-account" @browse="browseAccount(setLoanAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.interest_account')" :error="form.errors.value.interest_account">
          <PickerSelect :id="f.id" v-model="form.interestAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="loan-interest-account" @browse="browseAccount(setInterestAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.loan.field.payment_account')" :error="form.errors.value.payment_account" :hint="form.tr('contract.loan.hint.payment_account')">
          <PickerSelect :id="f.id" v-model="form.paymentAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="payment-account" @browse="browseAccount(setPaymentAccount)"/>
        </FormField>
        <p class="block-hint" data-test="payment-rule-hint">{{ form.tr('contract.loan.hint.payment_rule') }}</p>
      </fieldset>
    </template>
  </ContractDialogFrame>
</template>

<style scoped src="./contractKindDialog.css"></style>
