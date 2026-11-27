<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Contract} from '@/api/gen/contract'
import AmountInput from '@/components/AmountInput.vue'
import FormField from '@/components/FormField.vue'
import TimeInput from '@/components/TimeInput.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useShell} from '@/shell/store'
import {LOAN_PERIODS_MAX, useLoanPaymentsForm} from './loanPaymentsForm'

// Диалог «Рассчитать платежи» по кредиту: «Рассчитать» (Ctrl+Enter) показывает исходную точку и предварительную таблицу платежей,
// «Создать» создает по ней черновики платежей; затем показывается, сколько создано и какие даты пропущены
const props = defineProps<{ contract: Contract }>()
// created - черновики созданы (список операций нужно перечитать)
const emit = defineEmits<{ close: []; created: [ids: string[]] }>()

const shell = useShell()
const form = useLoanPaymentsForm(props.contract)
const {tr, busy, errors, generalError, preview, createdIds} = form
const formId = useId()

const calcLabel = computed(() => tr('contract.loan_payments.calculate'))
const calcHint = computed(() => hotkeyHint(tr, 'dialog.hint.loan_calculate', 'Ctrl+Enter'))
const done = computed(() => createdIds.value !== null)

async function onCalculate(): Promise<void> {
  if (busy.value || done.value) return
  await form.calculate()
}

async function onCreate(): Promise<void> {
  if (busy.value || done.value || !preview.value) return
  const ids = await form.create()
  if (ids) emit('created', ids)
}
</script>

<template>
  <BaseDialog :title="tr('dialog.loan_payments.title')" resizable bounds-key="loan_payments" submit-on-ctrl-enter default-width="min(720px, 92vw)" @close="emit('close')" @submit="onCalculate">
    <form :id="formId" class="payments-form" novalidate @submit.prevent="onCalculate">
      <FormField v-slot="f" :label="tr('contract.loan_payments.field.periods')" :error="errors.periods">
        <input :id="f.id" :value="form.periods.value" type="number" min="1" :max="LOAN_PERIODS_MAX" step="1" class="count" :disabled="done" :aria-invalid="f.invalid || undefined"
               :aria-describedby="f.describedBy" data-test="periods" @input="form.periods.value = ($event.target as HTMLInputElement).value">
      </FormField>
      <FormField v-slot="f" :label="tr('contract.loan_payments.field.include_drafts')" :hint="tr('contract.loan_payments.hint.include_drafts')">
        <input :id="f.id" v-model="form.drafts.value" type="checkbox" class="check" :disabled="done" :aria-describedby="f.describedBy" data-test="include-drafts">
      </FormField>
      <FormField v-slot="f" :label="form.valueLabel.value" :error="errors.value" :hint="tr('contract.loan_payments.hint.value')">
        <div class="with-mark">
          <AmountInput :id="f.id" v-model="form.value.value" :digits="form.digits" :separator="shell.decimalSeparator.value" :disabled="done" :invalid="f.invalid"
                       :aria-describedby="f.describedBy" data-test="value"/>
          <span class="mark">{{ form.currencyMark }}</span>
        </div>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.remind_drafts.field.time')" :error="errors.time_of_day" :hint="tr('contract.remind_drafts.hint')">
        <TimeInput :id="f.id" v-model="form.time.value" :disabled="done" :invalid="f.invalid" :described-by="f.describedBy" data-test="time"/>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
    </form>

    <div v-if="preview" class="preview" data-test="preview">
      <dl class="start">
        <dt>{{ tr('contract.loan_payments.start_date') }}</dt><dd data-test="start-date">{{ preview.startDate }}</dd>
        <dt>{{ tr('contract.loan_payments.debt') }}</dt><dd data-test="debt">{{ preview.debt }}</dd>
        <dt>{{ tr('contract.loan_payments.remaining') }}</dt><dd data-test="remaining">{{ preview.remaining }}</dd>
        <dt>{{ form.valueLabel.value }}</dt>
        <dd>
          <span data-test="computed-value">{{ preview.computedValue }}</span>
          <button v-if="!done" type="button" class="link" data-test="apply-computed" :title="tr('contract.loan_payments.apply_hint')" @click="form.applyComputed()">
            {{ tr('contract.loan_payments.apply') }}
          </button>
        </dd>
      </dl>
      <table class="rows">
        <thead>
        <tr>
          <th>{{ tr('contract.loan_payments.column.date') }}</th>
          <th class="num">{{ tr('contract.loan_payment.field.body') }}</th>
          <th class="num">{{ tr('contract.loan_payment.field.interest') }}</th>
          <th class="num">{{ tr('contract.loan_payment.field.total') }}</th>
          <th class="num">{{ tr('contract.loan_payments.column.debt_after') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="(r, i) in preview.rows" :key="i" data-test="preview-row">
          <td>{{ r.date }}</td>
          <td class="num">{{ r.body }}</td>
          <td class="num">{{ r.interest }}</td>
          <td class="num">{{ r.total }}</td>
          <td class="num">{{ r.debtAfter }}</td>
        </tr>
        <tr v-if="preview.rows.length === 0" class="empty">
          <td colspan="5">{{ tr('contract.loan_payments.empty') }}</td>
        </tr>
        </tbody>
      </table>
      <p v-if="createdIds" data-test="created">{{ tr('contract.remind_drafts.created', {count: createdIds.length}) }}</p>
      <template v-if="preview.skipped.length > 0">
        <p>{{ tr('contract.remind_drafts.skipped') }}</p>
        <ul class="skipped">
          <li v-for="(s, i) in preview.skipped" :key="i" data-test="skipped">{{ s.date }} — {{ s.reason }}</li>
        </ul>
      </template>
    </div>

    <template #footer>
      <template v-if="!done">
        <button type="submit" class="btn" :form="formId" :disabled="busy" :title="calcHint" data-test="calculate">{{ calcLabel }}</button>
        <button type="button" class="btn" :disabled="busy || !preview" :title="tr('contract.loan_payments.create_hint')" data-test="create" @click="onCreate">
          {{ tr('dialog.remind_drafts.create') }}
        </button>
      </template>
      <button type="button" class="btn" data-test="close" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ done ? tr('dialog.close') : tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.payments-form { min-width: 480px; }
.count { width: 8em; }
.check { justify-self: start; margin-top: 5px; }
.with-mark { display: flex; align-items: center; gap: 6px; }
.with-mark > :first-child { flex: 1; min-width: 0; }
.mark { min-width: 1.2em; color: var(--text-disabled); white-space: nowrap; }
.general-error { margin: 6px 0; color: var(--danger); }
.preview { margin-top: 8px; }
.start { display: grid; grid-template-columns: max-content 1fr; gap: 2px 12px; margin: 0 0 8px; }
.start dt { color: var(--text-disabled); }
.start dd { margin: 0; }
.link { margin-left: 8px; padding: 0; color: var(--accent); text-decoration: underline; background: none; border: none; cursor: pointer; }
.rows { width: 100%; border-collapse: collapse; }
.rows th, .rows td { padding: 3px 8px; text-align: left; white-space: nowrap; border-bottom: 1px solid var(--border); }
.rows .num { text-align: right; font-variant-numeric: tabular-nums; }
.rows tr.empty td { color: var(--text-disabled); text-align: center; }
.skipped { margin: 4px 0; padding-left: 18px; }
</style>
