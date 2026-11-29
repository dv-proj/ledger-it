<script setup lang="ts">
import {computed} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useShell} from '@/shell/store'
import {enumLabel} from './labels'
import type {OperationCopy} from './operationForm'
import OperationDialog from './OperationDialog.vue'
import {OTHER_PAYMENT_OPERATION} from './operationRows'
import {useOtherPaymentForm} from './otherPaymentForm'

// Редактор «Прочего платежа» по вкладу, кредиту или договору с поставщиком: создание (batch не задана; copy - копия образца), изменение непроведенного или просмотр проведенного
const props = withDefaults(defineProps<{ contract: Contract; batch?: ContractBatch; copy?: OperationCopy }>(), {batch: undefined, copy: undefined})
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useOtherPaymentForm(props.contract, props.batch, props.copy)
const {viewOnly, tr, errors} = form
const browse = useBrowse()

const operationLabel = computed(() => enumLabel('contract_operation', props.batch?.operation ?? {id: OTHER_PAYMENT_OPERATION, label: OTHER_PAYMENT_OPERATION}))
const titleKey = computed(() => (viewOnly.value ? 'dialog.state_operation.title_view' : form.current.value ? 'dialog.state_operation.title_edit' : 'dialog.state_operation.title_new'))
const title = computed(() => tr(titleKey.value, {operation: operationLabel.value}))
const noneLabel = computed(() => tr('picker.not_set'))

const browseExpense = (): Promise<void> => browse('accounts', form.accounts.load, form.setExpenseAccount)
const browseAccount = (): Promise<void> => browse('accounts', form.accounts.load, form.setAccount)
</script>

<template>
  <OperationDialog :form="form" :title="title" bounds-key="other_payment_edit" @close="emit('close')" @saved="emit('saved', $event)">
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.date_time')" :error="form.dateError.value">
      <DateTimeField v-model="form.dateTime.text.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid" :described-by="f.describedBy"
                     :aria-label="tr('contract.deposit_op.field.date_time')" data-test="date-time"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.amount')" :error="errors.amount">
      <div class="with-mark">
        <span v-if="viewOnly" data-test="amount">{{ form.amount.value }}</span>
        <AmountInput v-else :id="f.id" :model-value="form.amount.value" :digits="form.digits" :separator="shell.decimalSeparator.value" :invalid="f.invalid"
                     :aria-describedby="f.describedBy" data-test="amount" @update:model-value="form.setAmount($event)"/>
        <span class="mark" data-test="amount-mark">{{ form.currencyMark }}</span>
      </div>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.other_payment.field.expense_account')" :error="errors.expense_account_id">
      <span v-if="viewOnly" data-test="expense-account">{{ form.accountText(form.expenseAccount.value, noneLabel) }}</span>
      <PickerSelect v-else :id="f.id" :model-value="form.expenseAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable
                    :invalid="f.invalid" :described-by="f.describedBy" data-test="expense-account" @update:model-value="form.setExpenseAccount($event)" @browse="browseExpense"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.other_payment.field.account')" :error="errors.account_id" :hint="viewOnly || !form.hasDefaultAccount ? undefined : tr('contract.other_payment.hint.account')">
      <span v-if="viewOnly" data-test="account">{{ form.accountText(form.account.value, form.emptyLabel.value) }}</span>
      <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accounts.choices.value" :empty-label="form.emptyLabel.value" browsable
                    :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseAccount"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.note')">
      <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note">
    </FormField>
  </OperationDialog>
</template>
