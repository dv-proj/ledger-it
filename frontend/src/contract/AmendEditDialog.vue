<script setup lang="ts">
import {computed} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateInput from '@/components/DateInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {useShell} from '@/shell/store'
import type {TermKey, TermsText} from './amend'
import {useAmendForm} from './amendForm'
import {enumLabel} from './labels'
import OperationDialog from './OperationDialog.vue'
import {AMEND_OPERATION} from './operationRows'
import {RATE_DIGITS} from './rate'
import {REMIND_DAY_MAX} from './remindRules'
import VendorLinesGrid from './VendorLinesGrid.vue'

// Редактор «Изменения условий» договора: дата-время, примечание и таблица условий своего вида - текущее значение и новое,
// измененные подсвечиваются; проведенная операция показывает «прежнее -> новое» только для чтения.
// У договора с поставщиком шаблон поставки - таблица строк под таблицей условий
const props = withDefaults(defineProps<{ contract: Contract; batch?: ContractBatch }>(), {batch: undefined})
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useAmendForm(props.contract, props.batch)
const {viewOnly, tr, errors, values} = form
const browse = useBrowse()

const operationLabel = computed(() => enumLabel('contract_operation', props.batch?.operation ?? {id: AMEND_OPERATION, label: AMEND_OPERATION}))
const titleKey = computed(() => (viewOnly.value ? 'dialog.state_operation.title_view' : form.current.value ? 'dialog.state_operation.title_edit' : 'dialog.state_operation.title_new'))
const title = computed(() => tr(titleKey.value, {operation: operationLabel.value}))
const noneLabel = computed(() => tr('picker.not_set'))
const shownColumn = computed(() => tr(viewOnly.value ? 'contract.amend.column.old' : 'contract.amend.column.current'))

type AccountKey = 'interest_account' | 'payout_account' | 'income_account' | 'payment_account' | 'expense_account'
const ACCOUNT_KEYS: readonly TermKey[] = ['interest_account', 'payout_account', 'income_account', 'payment_account', 'expense_account']
const isAccount = (k: TermKey): k is AccountKey => ACCOUNT_KEYS.includes(k)
const browseAccount = (key: AccountKey): Promise<void> => browse('accounts', form.accounts.load, (id) => form.setValue(key, id))
const browseLocation = (): Promise<void> => browse('locations', form.refs.loadLocations, (id) => form.setValue('location', id))
const textValue = (k: TermKey): string => {
  const v = k in values ? values[k as keyof TermsText] : ''
  return typeof v === 'string' ? v : ''
}
const setText = (k: Exclude<keyof TermsText, 'capitalization'>, v: string): void => form.setValue(k, v)
</script>

<template>
  <OperationDialog :form="form" :title="title" bounds-key="amend_edit" default-width="min(760px, 92vw)" @close="emit('close')" @saved="emit('saved', $event)">
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.date_time')" :error="form.dateError.value">
      <DateTimeField v-model="form.dateTime.text.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid" :described-by="f.describedBy"
                     :aria-label="tr('contract.deposit_op.field.date_time')" data-test="date-time"/>
    </FormField>
    <FormField v-slot="f" :label="tr('contract.deposit_op.field.note')">
      <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note">
    </FormField>
    <table class="terms" data-test="terms">
      <thead>
      <tr>
        <th>{{ tr('contract.amend.column.term') }}</th>
        <th>{{ shownColumn }}</th>
        <th>{{ tr('contract.amend.column.new') }}</th>
      </tr>
      </thead>
      <tbody>
      <tr v-for="row in form.rows.value" :key="row.key" class="term" :class="{changed: row.changed}" :data-test="`term-${row.key}`">
        <td class="label">{{ row.label }}</td>
        <td class="shown" data-test="shown">{{ row.shown }}</td>
        <td v-if="viewOnly" data-test="new">{{ row.newText }}</td>
        <td v-else>
          <DateInput v-if="row.key === 'date_end'" :model-value="values.date_end" clearable :aria-label="row.label" :invalid="!!errors.date_end" data-test="input"
                     @update:model-value="setText('date_end', $event)"/>
          <div v-else-if="row.key === 'rate'" class="with-mark">
            <AmountInput :model-value="values.rate" :digits="RATE_DIGITS" :separator="shell.decimalSeparator.value" :aria-label="row.label" :invalid="!!errors.rate" data-test="input"
                         @update:model-value="setText('rate', $event)"/>
            <span class="mark">%</span>
          </div>
          <input v-else-if="row.key === 'capitalization'" :checked="values.capitalization" type="checkbox" :aria-label="row.label" data-test="input"
                 @change="form.setValue('capitalization', ($event.target as HTMLInputElement).checked)">
          <div v-else-if="row.key === 'salary' || row.key === 'amount'" class="with-mark">
            <AmountInput :model-value="textValue(row.key)" :digits="form.digits" :separator="shell.decimalSeparator.value" :aria-label="row.label" :invalid="!!errors[row.key]"
                         data-test="input" @update:model-value="setText(row.key, $event)"/>
            <span class="mark">{{ form.currencyMark }}</span>
          </div>
          <input v-else-if="row.key === 'payments_count' || row.key === 'day_no'" :value="textValue(row.key)" type="number" min="1" step="1"
                 :max="row.key === 'day_no' ? REMIND_DAY_MAX[values.period_kind] : undefined" class="count" :aria-label="row.label" :aria-invalid="!!errors[row.key] || undefined"
                 data-test="input" @input="setText(row.key, ($event.target as HTMLInputElement).value)">
          <select v-else-if="row.key === 'repayment_kind'" :value="values.repayment_kind" :aria-label="row.label" :aria-invalid="!!errors.repayment_kind || undefined" data-test="input"
                  @change="setText('repayment_kind', ($event.target as HTMLSelectElement).value)">
            <option value="">{{ noneLabel }}</option>
            <option v-for="k in form.repaymentChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
          </select>
          <select v-else-if="row.key === 'period_kind'" :value="values.period_kind" :aria-label="row.label" :aria-invalid="!!errors.period_kind || undefined" data-test="input"
                  @change="setText('period_kind', ($event.target as HTMLSelectElement).value)">
            <option value="">{{ noneLabel }}</option>
            <option v-for="p in form.periodChoices.value" :key="p.id" :value="p.id">{{ p.label }}</option>
          </select>
          <PickerSelect v-else-if="row.key === 'location'" :model-value="values.location" state-key="location" :options="form.refs.locationChoices.value" :empty-label="noneLabel" browsable
                        :aria-label="row.label" :invalid="!!errors.location" data-test="input" @update:model-value="setText('location', $event)" @browse="browseLocation"/>
          <span v-else-if="row.key === 'template'" class="computed" data-test="input">{{ form.templateNewText.value }}</span>
          <PickerSelect v-else-if="isAccount(row.key)" :model-value="textValue(row.key)" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                        :aria-label="row.label" :invalid="!!errors[row.key]" data-test="input" @update:model-value="setText(row.key, $event)"
                        @browse="isAccount(row.key) && browseAccount(row.key)"/>
          <p v-if="errors[row.key]" class="cell-error" role="alert" data-test="term-error">{{ errors[row.key] }}</p>
        </td>
      </tr>
      </tbody>
    </table>
    <fieldset v-if="form.isVendor" class="block" data-test="vendor-template">
      <legend>{{ tr('contract.vendor.field.template') }}</legend>
      <VendorLinesGrid :lines="form.template" :item-choices="form.refs.itemChoiceList.value" :item-text="form.refs.itemText" :load-items="form.refs.loadItems" :tr="tr" :readonly="viewOnly"/>
      <p class="sum" data-test="template-sum">{{ tr('contract.vendor.field.amount_sum') }}: {{ form.template.sumText.value }}</p>
    </fieldset>
  </OperationDialog>
</template>

<style scoped>
.terms { width: 100%; margin-top: 8px; border-collapse: collapse; table-layout: fixed; }
.terms th, .terms td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.terms th:first-child { width: 30%; }
.terms th:nth-child(2) { width: 30%; }
.terms td.shown { color: var(--text-disabled); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.terms tr.changed td.label { font-weight: 600; }
.terms tr.changed td { background: var(--hover); }
.terms select, .terms .count { width: 100%; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.computed { color: var(--text-disabled); }
.block { margin: 8px 0 0; padding: 4px 8px 6px; border: 1px solid var(--border); }
.sum { margin: 4px 0 0; }
</style>
