<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {useShell} from '@/shell/store'
import type {OperationCopy} from './operationForm'
import {usePayoutForm} from './payoutForm'

// Редактор выплаты по договору: создание (batch не задана; copy - копия образца), изменение неразнесенной или просмотр разнесенной
const props = withDefaults(defineProps<{ contract: Contract; batch?: ContractBatch; copy?: OperationCopy }>(), {batch: undefined, copy: undefined})
// saved - id операции после сохранения/разноски/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = usePayoutForm(props.contract, props.batch, props.copy)
const {lines, viewOnly, busy, tr} = form
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/разноски; подписи - как у полей и столбцов формы
const report = useFormViolationReport(form, {
  tr, root: formEl,
  captions: {
    header: {date_time: 'contract.payout.field.date_time', account_id: 'contract.payout.field.account'},
    line: {salary_account_id: 'contract.payout.grid.salary', account_id: 'contract.payout.grid.account', analytic_set_id: 'contract.payout.grid.analytic_set', amount: 'contract.payout.grid.amount'},
  },
})
const currentKey = ref<number | null>(null)

const title = computed(() => tr(viewOnly.value ? 'dialog.payout_edit.title_view' : form.current.value ? 'dialog.payout_edit.title_edit' : 'dialog.payout_edit.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.payout_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('contract.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))
const noneLabel = computed(() => tr('picker.not_set'))
// Нечитаемый текст даты: подсказка о формате (блокирует сохранение); иначе нарушение backend
const dateError = computed(() => (form.dateTime.invalid.value ? form.dateTime.hint.value : form.headerError('date_time')))

// Кнопки "..." у полей выбора: окно справочника в режиме выбора; после него списки перечитываются
const browse = useBrowse()
type Line = (typeof lines.value)[number]
const browseHeaderAccount = (): Promise<void> => browse('accounts', form.loadAccounts, form.setAccount)
const browseLineAccount = (line: Line): Promise<void> => browse('accounts', form.loadAccounts, (id) => form.setLineAccount(line, id))
const browseLineAnalyticSet = (line: Line): Promise<void> => browse('analyticSets', form.loadAnalyticSets, (id) => form.setLineAnalyticSet(line, id), line.analyticSet)
const browseSalary = (line: Line): Promise<void> => browse('salaryAccounts', form.loadSalaryAccounts, (id) => form.setSalary(line, id))

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await report.run(form.submit, 'save')
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненной выплаты
async function onSubmitAndPost(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const r = await report.run(form.submitAndPost, (r) => (r.id ? 'post' : 'save'))
  if (r.id) emit('saved', r.id)
  if (r.posted) emit('close')
}

async function onUnpost(): Promise<void> {
  if (!viewOnly.value || busy.value) return
  if (await report.run(form.unpost, 'unpost')) {
    const id = form.current.value?.id
    if (id) emit('saved', id)
  }
}

// Shift+F9 - отменить разноску, Ctrl+F8 - удалить текущую строку; Ctrl+Enter и Ctrl+Shift+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F9' && e.shiftKey) {
    e.preventDefault()
    void onUnpost()
  } else if (e.key === 'F8' && e.ctrlKey && !viewOnly.value && currentKey.value !== null) {
    e.preventDefault()
    form.removeLine(currentKey.value)
    currentKey.value = null
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="payout_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(900px, 90vw)"
              default-height="min(600px, 85vh)" @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form ref="formEl" :id="formId" class="payout-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('contract.payout.view_notice') }}</p>
      <FormField v-slot="f" :label="tr('contract.payout.field.date_time')" :error="dateError">
        <DateTimeField v-model="form.dateTime.text.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid" :described-by="f.describedBy"
                       :aria-label="tr('contract.payout.field.date_time')" data-test="date-time"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.payout.field.account')" :error="form.headerError('account_id')">
        <div class="with-mark">
          <span v-if="viewOnly" data-test="account">{{ form.accountText(form.account.value) }}</span>
          <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseHeaderAccount"/>
          <span class="mark" data-test="account-mark">{{ form.accountMark(form.account.value) }}</span>
        </div>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.payout.field.note')">
        <input :id="f.id" :value="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note" @input="form.setNote(($event.target as HTMLInputElement).value)">
      </FormField>

      <div class="table-wrap grid-wrap">
        <table v-grid-nav class="grid">
          <thead>
          <tr>
            <th>{{ tr('contract.payout.grid.salary') }}</th>
            <th>{{ tr('contract.payout.grid.direction') }}</th>
            <th>{{ tr('contract.payout.grid.account') }}</th>
            <th :title="tr('contract.payout.grid.analytic_set_hint')">{{ tr('contract.payout.grid.analytic_set') }}</th>
            <th class="num">{{ tr('contract.payout.grid.amount') }}</th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" data-test="line" @focusin="currentKey = line.key">
            <template v-if="viewOnly">
              <td>{{ form.salaryText(line.salary) }}</td>
              <td>{{ form.directionOf(line) }}</td>
              <td>{{ form.accountText(line.account) }}</td>
              <td data-test="line-analytic-set">{{ form.analyticSetText(line.analyticSet) }}</td>
              <td class="num">{{ line.amount }} <span class="mark" data-test="amount-mark">{{ form.accountMark(line.account) }}</span></td>
              <td/>
            </template>
            <template v-else>
              <td>
                <PickerSelect :model-value="line.salary" state-key="salary_account" :options="form.salaryChoices.value" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'salary_account_id')" :aria-label="tr('contract.payout.grid.salary')" :title="form.lineError(line, 'salary_account_id') || undefined"
                              data-test="salary" @update:model-value="form.setSalary(line, $event)" @browse="browseSalary(line)"/>
                <p v-if="form.lineError(line, 'salary_account_id')" class="cell-error" role="alert">{{ form.lineError(line, 'salary_account_id') }}</p>
              </td>
              <td data-test="line-direction">{{ form.directionOf(line) }}</td>
              <td>
                <PickerSelect :model-value="line.account" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'account_id')" :aria-label="tr('contract.payout.grid.account')" :title="form.lineError(line, 'account_id') || tr('contract.payout.grid.account_hint')"
                              data-test="line-account" @update:model-value="form.setLineAccount(line, $event)" @browse="browseLineAccount(line)"/>
                <p v-if="form.lineError(line, 'account_id')" class="cell-error" role="alert">{{ form.lineError(line, 'account_id') }}</p>
              </td>
              <td>
                <PickerSelect :model-value="line.analyticSet" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="tr('contract.payout.grid.analytic_set_empty')" browsable
                              :invalid="!!form.lineError(line, 'analytic_set_id')" :aria-label="tr('contract.payout.grid.analytic_set')"
                              :title="form.lineError(line, 'analytic_set_id') || tr('contract.payout.grid.analytic_set_hint')"
                              data-test="line-analytic-set" @update:model-value="form.setLineAnalyticSet(line, $event)" @browse="browseLineAnalyticSet(line)"/>
                <p v-if="form.lineError(line, 'analytic_set_id')" class="cell-error" role="alert">{{ form.lineError(line, 'analytic_set_id') }}</p>
              </td>
              <td>
                <div class="with-mark">
                  <AmountInput :model-value="line.amount" :digits="form.digits" :separator="shell.decimalSeparator.value" data-test="amount"
                               :invalid="!!form.lineError(line, 'amount')" :aria-label="tr('contract.payout.grid.amount')" @update:model-value="form.setAmount(line, $event)"/>
                  <span class="mark" data-test="amount-mark">{{ form.accountMark(line.account) }}</span>
                </div>
                <p v-if="form.lineError(line, 'amount')" class="cell-error" role="alert">{{ form.lineError(line, 'amount') }}</p>
              </td>
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" data-test="remove-line" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('contract.payout.grid.delete_row')"
                        @click="form.removeLine(line.key)">×</button>
              </td>
            </template>
          </tr>
          </tbody>
        </table>
      </div>
      <div class="total-row">
        <button v-if="!viewOnly" type="button" class="btn" data-test="add-line" @click="form.addLine()">{{ tr('contract.payout.grid.add_row') }}</button>
        <span class="total" :title="tr('contract.payout.net_hint')">
          {{ tr('contract.payout.net') }}: <b data-test="net">{{ form.netText.value }}</b> <span data-test="net-mark">{{ form.netMark.value }}</span>
        </span>
      </div>

      <ul v-if="form.generalErrors.value.length > 0" class="general-error" role="alert" data-test="general-errors">
        <li v-for="(m, i) in form.generalErrors.value" :key="i">{{ m }}</li>
      </ul>
      <ViolationsDialog v-if="report.view.value" :title="report.view.value.title" :lines="report.view.value.lines" @close="report.close"/>
    </form>
    <template #footer>
      <template v-if="viewOnly">
        <button type="button" class="btn" data-test="unpost" :disabled="busy" :title="unpostHint" @click="onUnpost">{{ unpostLabel }}</button>
      </template>
      <template v-else>
        <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
        <button type="button" class="btn" data-test="save-and-post" :disabled="busy" :title="postHint" @click="onSubmitAndPost">{{ postLabel }}</button>
      </template>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ viewOnly ? tr('dialog.close') : tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.payout-form { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 600px; }
.notice { margin: 0; color: var(--text-disabled); }
.grid-wrap { flex: 1 1 160px; min-height: 120px; margin-top: 6px; }
.grid { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.with-mark { display: flex; align-items: center; gap: 6px; }
.with-mark > :first-child { flex: 1; min-width: 0; }
.mark { min-width: 1.2em; color: var(--text-disabled); white-space: nowrap; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
td.del, th.del { width: 32px; }
.total-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 4px; }
.total { font-variant-numeric: tabular-nums; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
