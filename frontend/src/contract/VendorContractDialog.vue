<script setup lang="ts">
import type {Contract} from '@/api/gen/contract'
import {computed} from 'vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import VendorLinesGrid from './VendorLinesGrid.vue'
import ContractDialogFrame from './ContractDialogFrame.vue'
import {VENDOR_KIND, useContractForm} from './contractForm'
import {useContractKindDialog} from './contractKindDialog'

// Диалог договора с поставщиком: счета на основной вкладке, склад и шаблон поставки - на своей вкладке; напоминания - только для поставки
const props = withDefaults(defineProps<{ contract?: Contract }>(), {contract: undefined})
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const form = useContractForm(props.contract, VENDOR_KIND)
const {noneLabel, browseAccount, browseLocation} = useContractKindDialog(form)
const tabs = computed(() => [{id: 'template', label: form.tr('contract.vendor.field.template')}])
const setBalanceAccount = (id: string): void => void (form.balanceAccount.value = id)
const setExpenseAccount = (id: string): void => void (form.expenseAccount.value = id)
</script>

<template>
  <ContractDialogFrame :form="form" bounds-key="contract_edit_vendor" :tabs="tabs" default-width="min(820px, 92vw)" @close="emit('close')" @saved="emit('saved', $event)" @amend="emit('amend')">
    <template #main>
      <fieldset class="block" data-test="vendor-block">
        <legend>{{ form.tr('contract.vendor.title') }}</legend>
        <FormField v-if="form.balance.value" :label="form.tr('contract.vendor.field.balance')" :hint="form.tr('contract.vendor.hint.balance')">
          <span :class="{negative: form.balance.value.debt}" data-test="vendor-balance">{{ form.balance.value.text }}</span>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.vendor.field.balance_account')" :error="form.errors.value.balance_account" :hint="form.tr('contract.vendor.hint.balance_account')">
          <PickerSelect :id="f.id" v-model="form.balanceAccount.value" state-key="account" :options="form.currencyAccounts.value" :empty-label="noneLabel" browsable :disabled="form.locked.value || form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="balance-account" @browse="browseAccount(setBalanceAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.vendor.field.expense_account')" :error="form.errors.value.expense_account" :hint="form.tr('contract.vendor.hint.expense_account')">
          <PickerSelect :id="f.id" v-model="form.expenseAccount.value" state-key="account" :options="form.currencyAccounts.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="expense-account" @browse="browseAccount(setExpenseAccount)"/>
        </FormField>
      </fieldset>
    </template>
    <template #tab-template>
      <div data-test="vendor-template">
        <FormField v-slot="f" :label="form.tr('contract.vendor.field.location')" :error="form.errors.value.location">
          <PickerSelect :id="f.id" v-model="form.location.value" state-key="location" :options="form.refs.locationChoices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="location" @browse="browseLocation"/>
        </FormField>
        <VendorLinesGrid :lines="form.template" :item-choices="form.refs.itemChoiceList.value" :item-text="form.refs.itemText" :load-items="form.refs.loadItems" :tr="form.tr"
                         :readonly="form.termsLocked.value"/>
        <FormField :label="form.tr('contract.vendor.field.amount_sum')">
          <span data-test="amount-sum">{{ form.template.sumText.value }}</span>
        </FormField>
      </div>
    </template>
    <template #remind-hint>
      <p class="block-hint">{{ form.tr('contract.vendor.hint.remind') }}</p>
    </template>
  </ContractDialogFrame>
</template>

<style scoped src="./contractKindDialog.css"></style>
