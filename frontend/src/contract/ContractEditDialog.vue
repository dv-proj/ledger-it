<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {Contract} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateInput from '@/components/DateInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useShell} from '@/shell/store'
import {useContractForm} from './contractForm'
import {RATE_DIGITS} from './rate'
import {REMIND_DAY_MAX, REMIND_PERIODS, type RemindRuleRow} from './remindRules'
import VendorLinesGrid from './VendorLinesGrid.vue'

// Редактор договора: создание (contract не задан; kind - вид нового договора) или изменение; у договора с операциями вид и валюта закрыты.
// Каркас общий; у вклада, работы, кредита и договора с поставщиком свои блоки параметров; блок «Напоминания» - у всех видов.
// После открытия договора условия только для чтения (меняются операцией «Изменение условий»), меняются примечание и напоминания
const props = withDefaults(defineProps<{ contract?: Contract; kind?: string }>(), {contract: undefined, kind: ''})
// saved - id договора после сохранения (по нему список выбирает строку)
// amend - открыть «Изменение условий» по этому договору (диалог договора при этом закрывается)
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const shell = useShell()
const form = useContractForm(props.contract, props.kind)
const {counterparty, kind, currency, dateStart, dateEnd, note, locked, termsLocked, busy, errors, generalError, tr, rules} = form
const formId = useId()
const browse = useBrowse()
// Строка правил с фокусом: Ctrl+F8 удаляет ее
const currentRuleKey = ref<number | null>(null)

const title = computed(() => tr(props.contract ? 'dialog.contract_edit.title_edit' : 'dialog.contract_edit.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const noneLabel = computed(() => tr('picker.not_set'))
const lockedHint = computed(() => (locked.value && !termsLocked.value ? tr('contract.hint.locked') : undefined))
const depositLockedHint = computed(() => (locked.value && !termsLocked.value ? tr('contract.deposit.hint.locked') : undefined))
const amendLabel = computed(() => tr('contract.button.amend'))
const periodChoices = computed(() => REMIND_PERIODS.map((id) => ({id, label: tr(`contract_remind_period.${id}`)})))
const dayMax = (row: RemindRuleRow): number | undefined => REMIND_DAY_MAX[row.period]

const browseCounterparty = (): Promise<void> => browse('counterparties', form.loadCounterparties, (id) => (counterparty.value = id))
const browseCurrency = (): Promise<void> => browse('currencies', form.loadCurrencies, (id) => (currency.value = id))
const browseAccount = (set: (id: string) => void): Promise<void> => browse('accounts', form.accounts.load, set)
const setDepositAccount = (id: string): void => void (form.depositAccount.value = id)
const setInterestAccount = (id: string): void => void (form.interestAccount.value = id)
const setPayoutAccount = (id: string): void => void (form.payoutAccount.value = id)
const setIncomeAccount = (id: string): void => void (form.incomeAccount.value = id)
const setLoanAccount = (id: string): void => void (form.loanAccount.value = id)
const setPaymentAccount = (id: string): void => void (form.paymentAccount.value = id)
const setStartAccount = (id: string): void => void (form.startAccount.value = id)
const setBalanceAccount = (id: string): void => void (form.balanceAccount.value = id)
const setExpenseAccount = (id: string): void => void (form.expenseAccount.value = id)
const browseLocation = (): Promise<void> => browse('locations', form.refs.loadLocations, (id) => (form.location.value = id))

form.loadAll()

async function onSubmit(): Promise<void> {
  if (busy.value) return
  const r = await form.submit()
  if (r.contract) emit('saved', r.contract.id)
  if (r.done) emit('close')
}

// Ctrl+F8 - удалить текущую строку правил; Ctrl+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F8' && e.ctrlKey && currentRuleKey.value !== null) {
    e.preventDefault()
    const row = rules.rows.value.find((r) => r.key === currentRuleKey.value)
    if (row && form.ruleLocked(row)) return
    rules.removeRow(currentRuleKey.value)
    currentRuleKey.value = null
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="contract_edit" submit-on-ctrl-enter default-width="min(720px, 90vw)" @close="emit('close')" @submit="onSubmit" @keydown="onKeydown">
    <form :id="formId" class="contract-form" novalidate @submit.prevent="onSubmit">
      <div v-if="termsLocked" class="terms-locked" data-test="terms-locked">
        <span>{{ tr('contract.hint.terms_locked') }}</span>
        <button v-if="form.canAmend.value" type="button" class="btn" data-test="amend" :title="tr('contract.button.amend_hint')" @click="emit('amend')">{{ amendLabel }}</button>
      </div>
      <FormField v-slot="f" :label="tr('contract.field.counterparty')" :error="errors.counterparty">
        <PickerSelect :id="f.id" v-model="counterparty" state-key="counterparty" :options="form.counterpartyChoices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="counterparty" @browse="browseCounterparty"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.kind')" :error="errors.kind" :hint="lockedHint">
        <select :id="f.id" v-model="kind" :disabled="locked || termsLocked" data-test="kind" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="k in form.kindChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
        </select>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.currency')" :error="errors.currency">
        <PickerSelect :id="f.id" v-model="currency" state-key="currency" :options="form.currencyChoices.value" :empty-label="noneLabel" browsable :disabled="locked || termsLocked"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="currency" @browse="browseCurrency"/>
      </FormField>
      <FormField :label="tr('contract.field.state')">
        <span data-test="state">{{ form.stateLabel.value }}</span>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.date_start')" :error="errors.date_start">
        <DateInput :id="f.id" v-model="dateStart" clearable :disabled="termsLocked" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-start"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.date_end')" :error="errors.date_end">
        <DateInput :id="f.id" v-model="dateEnd" clearable :disabled="termsLocked" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-end"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.field.note')">
        <input :id="f.id" v-model="note" type="text" autocomplete="off" data-test="note">
      </FormField>

      <fieldset v-if="form.isDeposit.value" class="block" data-test="deposit-block">
        <legend>{{ tr('contract.deposit.title') }}</legend>
        <FormField v-slot="f" :label="tr('contract.deposit.field.rate')" :error="errors.rate">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.rate.value" :digits="RATE_DIGITS" :separator="shell.decimalSeparator.value" :disabled="termsLocked" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="rate"/>
            <span class="mark">%</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.deposit.field.capitalization')">
          <input :id="f.id" v-model="form.capitalization.value" type="checkbox" class="check" :disabled="termsLocked" data-test="capitalization">
        </FormField>
        <FormField v-slot="f" :label="tr('contract.deposit.field.deposit_account')" :error="errors.deposit_account" :hint="depositLockedHint">
          <PickerSelect :id="f.id" v-model="form.depositAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="locked || termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="deposit-account" @browse="browseAccount(setDepositAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.deposit.field.interest_account')" :error="errors.interest_account">
          <PickerSelect :id="f.id" v-model="form.interestAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="interest-account" @browse="browseAccount(setInterestAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.deposit.field.payout_account')" :error="errors.payout_account" :hint="tr('contract.deposit.hint.payout_account')">
          <PickerSelect :id="f.id" v-model="form.payoutAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="payout-account" @browse="browseAccount(setPayoutAccount)"/>
        </FormField>
        <template v-if="form.canStart.value">
          <FormField v-slot="f" :label="tr('contract.deposit.field.start_amount')" :error="errors.start_amount">
            <div class="with-mark">
              <AmountInput :id="f.id" v-model="form.startAmount.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :invalid="f.invalid"
                           :aria-describedby="f.describedBy" data-test="start-amount"/>
              <span class="mark" data-test="start-amount-mark">{{ form.currencyMark.value }}</span>
            </div>
          </FormField>
          <FormField v-slot="f" :label="tr('contract.deposit.field.start_account')" :error="errors.start_account">
            <PickerSelect :id="f.id" v-model="form.startAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable
                          :invalid="f.invalid" :described-by="f.describedBy" data-test="start-account" @browse="browseAccount(setStartAccount)"/>
          </FormField>
          <FormField v-slot="f" :label="tr('contract.deposit.field.start_open')" :hint="tr('contract.deposit.hint.start_open')">
            <input :id="f.id" v-model="form.startOpen.value" type="checkbox" class="check" :aria-describedby="f.describedBy" data-test="start-open">
          </FormField>
        </template>
      </fieldset>

      <fieldset v-if="form.isWork.value" class="block" data-test="work-block">
        <legend>{{ tr('contract.work.title') }}</legend>
        <FormField v-slot="f" :label="tr('contract.work.field.salary')" :error="errors.salary" :hint="tr('contract.work.hint.salary')">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.salary.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :disabled="termsLocked" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="salary"/>
            <span class="mark" data-test="salary-mark">{{ form.currencyMark.value }}</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.work.field.income_account')" :error="errors.income_account" :hint="tr('contract.work.hint.income_account')">
          <PickerSelect :id="f.id" v-model="form.incomeAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="income-account" @browse="browseAccount(setIncomeAccount)"/>
        </FormField>
      </fieldset>

      <fieldset v-if="form.isLoan.value" class="block" data-test="loan-block">
        <legend>{{ tr('contract.loan.title') }}</legend>
        <FormField v-slot="f" :label="tr('contract.loan.field.rate')" :error="errors.rate">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.rate.value" :digits="RATE_DIGITS" :separator="shell.decimalSeparator.value" :disabled="termsLocked" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="loan-rate"/>
            <span class="mark">%</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.revolving')" :hint="tr('contract.loan.hint.revolving')">
          <input :id="f.id" v-model="form.revolving.value" type="checkbox" class="check" :disabled="termsLocked" :aria-describedby="f.describedBy" data-test="loan-revolving">
        </FormField>
        <FormField v-slot="f" :label="tr(form.revolving.value ? 'contract.loan.field.limit' : 'contract.loan.field.amount')" :error="errors.amount">
          <div class="with-mark">
            <AmountInput :id="f.id" v-model="form.amount.value" :digits="form.digits.value" :separator="shell.decimalSeparator.value" :disabled="termsLocked" :invalid="f.invalid"
                         :aria-describedby="f.describedBy" data-test="loan-amount"/>
            <span class="mark" data-test="loan-amount-mark">{{ form.currencyMark.value }}</span>
          </div>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.payments_count')" :error="errors.payments_count">
          <input :id="f.id" :value="form.paymentsCount.value" type="number" min="1" step="1" class="count" :disabled="termsLocked" :aria-invalid="f.invalid || undefined"
                 :aria-describedby="f.describedBy" data-test="payments-count" @input="form.paymentsCount.value = ($event.target as HTMLInputElement).value">
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.repayment_kind')" :error="errors.repayment_kind">
          <select :id="f.id" v-model="form.repaymentKind.value" :disabled="termsLocked" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" data-test="repayment-kind">
            <option value="">{{ noneLabel }}</option>
            <option v-for="k in form.repaymentKindChoices.value" :key="k.id" :value="k.id">{{ k.label }}</option>
          </select>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.loan_account')" :error="errors.loan_account" :hint="tr('contract.loan.hint.loan_account')">
          <PickerSelect :id="f.id" v-model="form.loanAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="locked || termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="loan-account" @browse="browseAccount(setLoanAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.interest_account')" :error="errors.interest_account">
          <PickerSelect :id="f.id" v-model="form.interestAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="loan-interest-account" @browse="browseAccount(setInterestAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.loan.field.payment_account')" :error="errors.payment_account" :hint="tr('contract.loan.hint.payment_account')">
          <PickerSelect :id="f.id" v-model="form.paymentAccount.value" state-key="account" :options="form.accounts.choices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="payment-account" @browse="browseAccount(setPaymentAccount)"/>
        </FormField>
        <p class="block-hint" data-test="payment-rule-hint">{{ tr('contract.loan.hint.payment_rule') }}</p>
      </fieldset>

      <fieldset v-if="form.isVendor.value" class="block" data-test="vendor-block">
        <legend>{{ tr('contract.vendor.title') }}</legend>
        <FormField v-if="form.balance.value" :label="tr('contract.vendor.field.balance')" :hint="tr('contract.vendor.hint.balance')">
          <span :class="{negative: form.balance.value.debt}" data-test="vendor-balance">{{ form.balance.value.text }}</span>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.vendor.field.balance_account')" :error="errors.balance_account" :hint="tr('contract.vendor.hint.balance_account')">
          <PickerSelect :id="f.id" v-model="form.balanceAccount.value" state-key="account" :options="form.currencyAccounts.value" :empty-label="noneLabel" browsable :disabled="locked || termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="balance-account" @browse="browseAccount(setBalanceAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.vendor.field.expense_account')" :error="errors.expense_account" :hint="tr('contract.vendor.hint.expense_account')">
          <PickerSelect :id="f.id" v-model="form.expenseAccount.value" state-key="account" :options="form.currencyAccounts.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="expense-account" @browse="browseAccount(setExpenseAccount)"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.vendor.field.location')" :error="errors.location">
          <PickerSelect :id="f.id" v-model="form.location.value" state-key="location" :options="form.refs.locationChoices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="location" @browse="browseLocation"/>
        </FormField>
        <p class="block-caption">{{ tr('contract.vendor.field.template') }}</p>
        <VendorLinesGrid :lines="form.template" :item-choices="form.refs.itemChoiceList.value" :item-text="form.refs.itemText" :load-items="form.refs.loadItems" :tr="tr"
                         :readonly="termsLocked"/>
        <FormField :label="tr('contract.vendor.field.amount_sum')">
          <span data-test="amount-sum">{{ form.template.sumText.value }}</span>
        </FormField>
        <p class="block-hint">{{ tr('contract.vendor.hint.remind') }}</p>
      </fieldset>

      <fieldset class="block" data-test="remind-block">
        <legend>{{ tr('contract.remind.title') }}</legend>
        <table v-grid-nav class="grid">
          <thead>
          <tr>
            <th>{{ tr('contract.remind.column.operation') }}</th>
            <th>{{ tr('contract.remind.column.period') }}</th>
            <th :title="tr('contract.remind.column.day_hint')">{{ tr('contract.remind.column.day') }}</th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="row in rules.rows.value" :key="row.key" class="rule" data-test="rule" :title="form.ruleLocked(row) ? tr('contract.remind.locked_rule') : undefined"
              @focusin="currentRuleKey = row.key">
            <td>
              <select :value="row.operation" :disabled="form.ruleLocked(row)" :aria-label="tr('contract.remind.column.operation')" :aria-invalid="!!rules.rowError(row, 'operation_id') || undefined" data-test="rule-operation"
                      @change="rules.setField(row, 'operation_id', ($event.target as HTMLSelectElement).value)">
                <option value="">{{ noneLabel }}</option>
                <option v-for="o in form.ruleOperationChoices(row)" :key="o.id" :value="o.id">{{ o.label }}</option>
              </select>
              <p v-if="rules.rowError(row, 'operation_id')" class="cell-error" role="alert">{{ rules.rowError(row, 'operation_id') }}</p>
            </td>
            <td>
              <select :value="row.period" :disabled="form.ruleLocked(row)" :aria-label="tr('contract.remind.column.period')" :aria-invalid="!!rules.rowError(row, 'period_kind') || undefined" data-test="rule-period"
                      @change="rules.setField(row, 'period_kind', ($event.target as HTMLSelectElement).value)">
                <option value="">{{ noneLabel }}</option>
                <option v-for="p in periodChoices" :key="p.id" :value="p.id">{{ p.label }}</option>
              </select>
              <p v-if="rules.rowError(row, 'period_kind')" class="cell-error" role="alert">{{ rules.rowError(row, 'period_kind') }}</p>
            </td>
            <td>
              <input :value="row.day" type="number" :disabled="form.ruleLocked(row)" min="1" :max="dayMax(row)" step="1" class="day" :aria-label="tr('contract.remind.column.day')"
                     :aria-invalid="!!rules.rowError(row, 'day_no') || undefined" data-test="rule-day" @input="rules.setField(row, 'day_no', ($event.target as HTMLInputElement).value)">
              <p v-if="rules.rowError(row, 'day_no')" class="cell-error" role="alert">{{ rules.rowError(row, 'day_no') }}</p>
            </td>
            <td class="del">
              <button v-if="!form.ruleLocked(row)" type="button" class="row-del" tabindex="-1" data-test="remove-rule" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('contract.remind.delete_row')"
                      @click="rules.removeRow(row.key)">×</button>
            </td>
          </tr>
          </tbody>
        </table>
        <ul v-if="rules.generalErrors.value.length > 0" class="general-error" role="alert" data-test="rule-errors">
          <li v-for="(m, i) in rules.generalErrors.value" :key="i">{{ m }}</li>
        </ul>
      </fieldset>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.contract-form { min-width: 520px; }
.general-error { margin: 6px 0; color: var(--danger); }
ul.general-error { padding-left: 18px; }
.block { margin: 8px 0 0; padding: 4px 8px 6px; border: 1px solid var(--border); }
.with-mark { display: flex; align-items: center; gap: 6px; }
.with-mark > :first-child { flex: 1; min-width: 0; }
.mark { color: var(--text-disabled); }
.count { width: 8em; }
.block-hint { margin: 4px 0 0; font-size: 12px; color: var(--text-disabled); }
.block-caption { margin: 6px 0 2px; }
.negative { color: var(--danger); }
.terms-locked { display: flex; align-items: center; gap: 12px; margin: 0 0 8px; color: var(--text-disabled); }
.terms-locked .btn { flex: none; }
.check { justify-self: start; margin-top: 5px; }
.grid { width: 100%; border-collapse: collapse; }
.grid th, .grid td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.grid select, .grid .day { width: 100%; }
td.del, th.del { width: 32px; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
</style>
