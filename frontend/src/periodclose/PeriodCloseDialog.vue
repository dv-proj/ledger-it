<script setup lang="ts">
import {onMounted, ref, useId} from 'vue'
import {useBrowse} from '@/catalog/browse'
import DateInput from '@/components/DateInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useViolationReport} from '@/docform/violationReport'
import {useI18n} from '@/i18n'
import {type AccountField, usePeriodCloseForm} from './closeForm'

// Диалог «Закрытие периода»: дата, примечание, счета капитала по валютам и предпросмотр операции закрытия
const emit = defineEmits<{ close: []; closed: [] }>()

const {t} = useI18n()
const form = usePeriodCloseForm()
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно сводки нарушений после неудачного закрытия; счета строки валюты подписываются как столбцы таблицы
const report = useViolationReport({
  tr: t,
  captions: {
    header: {close_date: 'period_close.field.date', income_account_id: 'period_close.grid.income_account', expense_account_id: 'period_close.grid.expense_account'},
  },
  // валюта названа в тексте нарушения счета, поэтому номер строки в сводке не нужен
  items: () => form.violationItems.value.map((x) => (x.line !== undefined ? {text: x.text, field: x.field} : x)),
  source: () => form.violations.value,
  root: () => formEl.value,
  titles: {post: 'period_close.violations_title'},
})

// Поля счетов строки валюты (имена полей API)
const ACCOUNT_FIELDS: readonly AccountField[] = ['income_account_id', 'expense_account_id']

const browse = useBrowse()
const browseAccount = (currencyId: string, field: AccountField): Promise<void> =>
  browse('accounts', form.loadAccounts, (id) => form.setAccount(currencyId, field, id))

// «Закрыть период»: подтверждение, затем закрытие; при успехе диалог закрывается, при нарушениях - сводка
async function onClose(): Promise<void> {
  if (form.busy.value || !(await form.confirm())) return
  const done = await report.run(form.submit, 'post')
  if (done) {
    emit('closed')
    emit('close')
  }
}

onMounted(() => void form.init())
</script>

<template>
  <!-- Клавиши диалога не доходят до вкладки под ним (F7, F8 и т. п.) -->
  <BaseDialog :title="t('period_close.dialog.title')" resizable bounds-key="period_close" alt-submit-on-ctrl-shift-enter default-width="min(1000px, 90vw)"
              default-height="min(680px, 85vh)" @close="emit('close')" @alt-submit="onClose" @keydown.stop>
    <form ref="formEl" :id="formId" class="close-form" novalidate @submit.prevent>
      <FormField v-slot="f" :label="t('period_close.field.date')" :error="form.dateError.value">
        <DateInput :id="f.id" v-model="form.dateText.value" :invalid="f.invalid" :described-by="f.describedBy" data-test="date"/>
      </FormField>
      <FormField v-slot="f" :label="t('period_close.field.note')">
        <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" data-test="note">
      </FormField>

      <table class="grid accounts">
        <thead>
        <tr>
          <th class="currency">{{ t('period_close.grid.currency') }}</th>
          <th>{{ t('period_close.grid.income_account') }}</th>
          <th>{{ t('period_close.grid.expense_account') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in form.accountRows.value" :key="row.currencyId" data-test="account-row">
          <td data-test="currency">{{ row.currency }}</td>
          <td v-for="field in ACCOUNT_FIELDS" :key="field">
            <PickerSelect :model-value="field === 'income_account_id' ? row.income : row.expense" state-key="account" :options="form.accountChoices(row.currencyId)" browsable
                          :invalid="!!form.accountError(row.index, field)" :title="form.accountError(row.index, field) || undefined"
                          :aria-label="t(field === 'income_account_id' ? 'period_close.grid.income_account' : 'period_close.grid.expense_account')"
                          :data-test="field === 'income_account_id' ? 'income-account' : 'expense-account'"
                          @update:model-value="form.setAccount(row.currencyId, field, $event)" @browse="browseAccount(row.currencyId, field)"/>
            <p v-if="form.accountError(row.index, field)" class="cell-error" role="alert" data-test="account-error">{{ form.accountError(row.index, field) }}</p>
          </td>
        </tr>
        <tr v-if="form.accountRows.value.length === 0 && form.preview.value" class="empty">
          <td colspan="3">{{ t('period_close.accounts_empty') }}</td>
        </tr>
        </tbody>
      </table>

      <h3 class="caption">{{ t('period_close.preview.title') }}</h3>
      <div class="table-wrap grid-wrap">
        <table class="grid">
          <thead>
          <tr>
            <th>{{ t('period_close.grid.account') }}</th>
            <th>{{ t('period_close.grid.counterparty') }}</th>
            <th class="num">{{ t('period_close.grid.debit') }}</th>
            <th class="num">{{ t('period_close.grid.credit') }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="l in form.lineRows.value" :key="l.key" data-test="preview-line">
            <td>{{ l.account }}</td>
            <td>{{ l.counterparty }}</td>
            <td class="num">{{ l.debit }}</td>
            <td class="num">{{ l.credit }}</td>
          </tr>
          <tr v-if="form.lineRows.value.length === 0 && form.preview.value" class="empty">
            <td colspan="4">{{ t('period_close.preview.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
      <table v-if="form.totals.value.length > 0" class="grid totals">
        <thead>
        <tr>
          <th>{{ t('period_close.grid.currency') }}</th>
          <th class="num">{{ t('period_close.column.income') }}</th>
          <th class="num">{{ t('period_close.column.expense') }}</th>
          <th class="num">{{ t('period_close.column.result') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="x in form.totals.value" :key="x.key" data-test="total">
          <td>{{ x.currency }}</td>
          <td class="num">{{ x.income }}</td>
          <td class="num">{{ x.expense }}</td>
          <td class="num">{{ x.result }}</td>
        </tr>
        </tbody>
      </table>

      <ul v-if="form.generalErrors.value.length > 0" class="general-error" role="alert" data-test="general-errors">
        <li v-for="(m, i) in form.generalErrors.value" :key="i">{{ m }}</li>
      </ul>
      <ViolationsDialog v-if="report.view.value" :title="report.view.value.title" :lines="report.view.value.lines" @close="report.close"/>
    </form>
    <template #footer>
      <button type="button" class="btn" data-test="close-period" :disabled="form.busy.value" :title="hotkeyHint(t, 'period_close.hint.close', 'Ctrl+Shift+Enter')"
              @click="onClose">{{ t('period_close.button.close') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.close-form { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 640px; }
.grid { width: 100%; border-collapse: collapse; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
th.currency { width: 20%; }
.num { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
.caption { margin: 8px 0 0; font-size: inherit; font-weight: 600; }
.totals { margin-top: 4px; }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
