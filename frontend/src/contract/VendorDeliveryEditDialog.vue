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
import {DELIVERY_OPERATION} from './operationRows'
import {useVendorDeliveryForm} from './vendorDeliveryForm'
import VendorLinesGrid from './VendorLinesGrid.vue'

// Редактор «Поставки» по договору с поставщиком: создание (batch не задана; copy - копия образца), изменение непроведенной или просмотр проведенной
const props = withDefaults(defineProps<{ contract: Contract; batch?: ContractBatch; copy?: OperationCopy }>(), {batch: undefined, copy: undefined})
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useVendorDeliveryForm(props.contract, props.batch, props.copy)
const {viewOnly, tr, errors} = form
const browse = useBrowse()

const operationLabel = computed(() => enumLabel('contract_operation', props.batch?.operation ?? {id: DELIVERY_OPERATION, label: DELIVERY_OPERATION}))
const titleKey = computed(() => (viewOnly.value ? 'dialog.state_operation.title_view' : form.current.value ? 'dialog.state_operation.title_edit' : 'dialog.state_operation.title_new'))
const title = computed(() => tr(titleKey.value, {operation: operationLabel.value}))
const noneLabel = computed(() => tr('picker.not_set'))
const locationHint = computed(() => (form.locationAccountText.value ? tr('doc.location_account', {account: form.locationAccountText.value}) : undefined))

const browseLocation = (): Promise<void> => browse('locations', form.refs.loadLocations, form.setLocation)
const browseAccount = (): Promise<void> => browse('accounts', form.accounts.load, form.setAccount)
</script>

<template>
  <OperationDialog :form="form" :title="title" bounds-key="vendor_delivery_edit" default-width="min(860px, 92vw)" @close="emit('close')" @saved="emit('saved', $event)">
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.date_time')" :error="form.dateError.value">
      <DateTimeField v-model="form.dateTime.text.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid" :described-by="f.describedBy"
                     :aria-label="tr('contract.deposit_op.field.date_time')" data-test="date-time"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.vendor.field.location')" :error="errors.location_id" :hint="locationHint">
      <span v-if="viewOnly" data-test="location">{{ form.locationText.value }}</span>
      <PickerSelect v-else :id="f.id" :model-value="form.location.value" state-key="location" :options="form.refs.locationChoices.value" :empty-label="noneLabel" browsable
                    :invalid="f.invalid" :described-by="f.describedBy" data-test="location" @update:model-value="form.setLocation($event)" @browse="browseLocation"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.vendor_delivery.field.account')" :error="errors.account_id">
      <span v-if="viewOnly" data-test="account">{{ form.accountText.value }}</span>
      <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                    :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseAccount"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.vendor_delivery.field.amount')" :error="errors.amount" :hint="viewOnly ? undefined : tr('contract.vendor_delivery.hint.amount')">
      <div class="with-mark">
        <span v-if="viewOnly" data-test="amount">{{ form.amount.value }}</span>
        <AmountInput v-else :id="f.id" :model-value="form.amount.value" :digits="form.digits" :separator="shell.decimalSeparator.value" :invalid="f.invalid"
                     :aria-describedby="f.describedBy" data-test="amount" @update:model-value="form.setAmount($event)"/>
        <span class="mark">{{ form.currencyMark }}</span>
      </div>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.note')">
      <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note">
    </FormField>
    <VendorLinesGrid :lines="form.lines" :item-choices="form.refs.itemChoiceList.value" :item-text="form.refs.itemText" :load-items="form.refs.loadItems" :tr="tr" :readonly="viewOnly"/>
    <FormField :label="tr('contract.vendor_delivery.field.lines_sum')">
      <span data-test="lines-sum">{{ form.lines.sumText.value }}</span>
    </FormField>
  </OperationDialog>
</template>
