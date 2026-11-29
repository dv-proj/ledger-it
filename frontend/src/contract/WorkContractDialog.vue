<script setup lang="ts">
import type {Contract} from '@/api/gen/contract'
import AmountInput from '@/components/AmountInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import ContractDialogFrame from './ContractDialogFrame.vue'
import {WORK_KIND, useContractForm} from './contractForm'
import {useContractKindDialog} from './contractKindDialog'

// Диалог трудового договора: оклад и счет доходов на основной вкладке
const props = withDefaults(defineProps<{ contract?: Contract }>(), {contract: undefined})
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const form = useContractForm(props.contract, WORK_KIND)
const {noneLabel, browseAccount, shell} = useContractKindDialog(form)
const setIncomeAccount = (id: string): void => void (form.incomeAccount.value = id)
</script>

<template>
  <ContractDialogFrame :form="form" bounds-key="contract_edit_work" @close="emit('close')" @saved="emit('saved', $event)" @amend="emit('amend')">
    <template #main>
      <fieldset class="block" data-test="work-block">
        <legend>{{ form.tr('contract.work.title') }}</legend>
        <FormField v-slot="f" :label="form.tr('contract.work.field.salary')" :error="form.errors.value.salary" :hint="form.tr('contract.work.hint.salary')">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.salary.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :disabled="form.termsLocked.value" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="salary"/>
            <span class="mark" data-test="salary-mark">{{ form.currencyMark.value }}</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="form.tr('contract.work.field.income_account')" :error="form.errors.value.income_account" :hint="form.tr('contract.work.hint.income_account')">
          <PickerSelect :id="f.id" v-model="form.incomeAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="form.termsLocked.value"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="income-account" @browse="browseAccount(setIncomeAccount)"/>
        </FormField>
      </fieldset>
    </template>
  </ContractDialogFrame>
</template>

<style scoped src="./contractKindDialog.css"></style>
