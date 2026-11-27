<script setup lang="ts">
import {computed} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useShell} from '@/shell/store'
import {useDepositOperationForm} from './depositOperationForm'
import type {OperationCopy} from './operationForm'
import OperationDialog from './OperationDialog.vue'
import type {AmountOperationId} from './operationRows'

// Редактор операции «сумма + счет» (пополнение, частичное снятие, начисление процентов вклада; получение кредита): создание (batch не задана),
// изменение непроведенной или просмотр проведенной (copy - новая операция-копия образца); поля - дата-время, сумма в валюте договора, счет-корреспондент и примечание
const props = withDefaults(defineProps<{ contract: Contract; operation: AmountOperationId; batch?: ContractBatch; copy?: OperationCopy }>(), {batch: undefined, copy: undefined})
// saved - id операции после сохранения/проведения/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useDepositOperationForm(props.contract, props.operation, props.batch, props.copy)
const {viewOnly, tr, errors} = form
const browse = useBrowse()

const titleKey = computed(() => (viewOnly.value ? 'dialog.state_operation.title_view' : form.current.value ? 'dialog.state_operation.title_edit' : 'dialog.state_operation.title_new'))
const title = computed(() => tr(titleKey.value, {operation: form.operationLabel.value}))
const accountText = computed(() => (form.account.value ? form.accounts.text(form.account.value) : form.emptyLabel.value))

const browseAccount = (): Promise<void> => browse('accounts', form.accounts.load, form.setAccount)
</script>

<template>
  <OperationDialog :form="form" :title="title" bounds-key="deposit_operation_edit" @close="emit('close')" @saved="emit('saved', $event)">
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
    <FormField v-slot="f" :label="form.accountLabel.value" :error="errors.account_id">
      <span v-if="viewOnly" data-test="account">{{ accountText }}</span>
      <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accounts.choices.value" :empty-label="form.emptyLabel.value" browsable
                    :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseAccount"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.note')">
      <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note">
    </FormField>
  </OperationDialog>
</template>
