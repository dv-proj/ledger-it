<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {AccountMovement} from '@/api/gen/account_movement'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {useShell} from '@/shell/store'
import {useMovementForm} from './movementForm'
import type {MovementCopy} from './movementList'

// Редактор документа «Движение по счету»: создание (doc не задан; copy - копия образца), изменение неразнесенного или просмотр разнесенного
const props = withDefaults(defineProps<{ doc?: AccountMovement; copy?: MovementCopy }>(), {doc: undefined, copy: undefined})
// saved - id документа после сохранения/разноски/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useMovementForm(props.doc, props.copy)
const {lines, viewOnly, busy, tr} = form
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/разноски; подписи - как у полей и столбцов формы
const report = useFormViolationReport(form, {
  tr, root: formEl,
  captions: {
    header: {date_time: 'account_movement.field.date_time', account_id: 'account_movement.field.account'},
    line: {account_id: 'account_movement.grid.account', amount: 'doc.violations.amount', analytic_set_id: 'account_movement.grid.analytic_set'},
  },
})
const currentKey = ref<number | null>(null)

const title = computed(() => tr(viewOnly.value ? 'account_movement.dialog.title_view' : form.current.value ? 'account_movement.dialog.title_edit' : 'account_movement.dialog.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('account_movement.dialog.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('account_movement.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))
const noneLabel = computed(() => tr('picker.not_set'))

// Кнопки "..." у полей выбора: окно справочника в режиме выбора; после него списки перечитываются
const browse = useBrowse()
type Line = (typeof lines.value)[number]
const browseHeaderAccount = (): Promise<void> => browse('accounts', form.loadAccounts, form.setAccount)
const browseLineAccount = (line: Line): Promise<void> => browse('accounts', form.loadAccounts, (id) => form.setLineAccount(line, id))
const browseLineAnalyticSet = (line: Line): Promise<void> => browse('analyticSets', form.loadAnalyticSets, (id) => form.setLineAnalyticSet(line, id), line.analyticSet)

// Ошибка поля счета строки: нарушение backend, иначе предупреждение о валюте
const lineAccountMessage = (line: Line): string => form.lineError(line, 'account_id') || form.lineAccountWarning(line)

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await report.run(form.submit, 'save')
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненного документа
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
  <BaseDialog :title="title" resizable bounds-key="account_movement_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(1000px, 90vw)"
              default-height="min(640px, 85vh)" @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form ref="formEl" :id="formId" class="movement-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('account_movement.view_notice') }}</p>
      <div class="pair">
        <FormField v-slot="f" :label="tr('account_movement.field.date_time')" :error="form.headerError('date_time')">
          <DateTimeField :model-value="form.dateTime.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                         :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('account_movement.field.date_time')" data-test="date-time"
                         @update:model-value="form.setDateTime"/>
        </FormField>
        <FormField v-slot="f" :label="tr('account_movement.field.currency')">
          <input :id="f.id" :value="form.currencyText.value" type="text" readonly tabindex="-1" data-test="currency">
        </FormField>
      </div>
      <FormField v-slot="f" :label="tr('account_movement.field.account')" :error="form.headerError('account_id')">
        <span v-if="viewOnly" data-test="account">{{ form.accountText(form.account.value) }}</span>
        <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseHeaderAccount"/>
      </FormField>
      <FormField v-slot="f" :label="tr('account_movement.field.note')">
        <input :id="f.id" :value="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note" @input="form.setNote(($event.target as HTMLInputElement).value)">
      </FormField>

      <div class="table-wrap grid-wrap">
        <table v-grid-nav class="grid">
          <thead>
          <tr>
            <th class="account">{{ tr('account_movement.grid.account') }}</th>
            <th class="num amount">{{ tr('account_movement.grid.expense') }}</th>
            <th class="num amount">{{ tr('account_movement.grid.income') }}</th>
            <th class="analyticSet">{{ tr('account_movement.grid.analytic_set') }}</th>
            <th>{{ tr('account_movement.grid.note') }}</th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" data-test="line" @focusin="currentKey = line.key">
            <template v-if="viewOnly">
              <td data-test="line-account">{{ form.accountText(line.account) }}</td>
              <td class="num" data-test="expense">{{ line.expense }}</td>
              <td class="num" data-test="income">{{ line.income }}</td>
              <td data-test="line-analytic-set">{{ form.analyticSetText(line.analyticSet) }}</td>
              <td data-test="line-note">{{ line.note }}</td>
              <td/>
            </template>
            <template v-else>
              <td>
                <PickerSelect :model-value="line.account" state-key="account" :options="form.lineAccountChoices(line)" :empty-label="noneLabel" browsable
                              :invalid="!!lineAccountMessage(line)" :aria-label="tr('account_movement.grid.account')" :title="lineAccountMessage(line) || undefined"
                              data-test="line-account" @update:model-value="form.setLineAccount(line, $event)" @browse="browseLineAccount(line)"/>
                <p v-if="lineAccountMessage(line)" class="cell-error" role="alert" data-test="line-account-error">{{ lineAccountMessage(line) }}</p>
              </td>
              <td>
                <AmountInput :model-value="line.expense" :digits="form.digits.value" :separator="shell.decimalSeparator.value" data-test="expense"
                             :invalid="!!form.lineError(line, 'amount')" :aria-label="tr('account_movement.grid.expense')" @update:model-value="form.setExpense(line, $event)"/>
                <p v-if="form.lineError(line, 'amount')" class="cell-error" role="alert">{{ form.lineError(line, 'amount') }}</p>
              </td>
              <td>
                <AmountInput :model-value="line.income" :digits="form.digits.value" :separator="shell.decimalSeparator.value" data-test="income"
                             :invalid="!!form.lineError(line, 'amount')" :aria-label="tr('account_movement.grid.income')" @update:model-value="form.setIncome(line, $event)"/>
              </td>
              <td>
                <PickerSelect :model-value="line.analyticSet" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'analytic_set_id')" :aria-label="tr('account_movement.grid.analytic_set')"
                              :title="form.lineError(line, 'analytic_set_id') || undefined"
                              data-test="line-analytic-set" @update:model-value="form.setLineAnalyticSet(line, $event)" @browse="browseLineAnalyticSet(line)"/>
                <p v-if="form.lineError(line, 'analytic_set_id')" class="cell-error" role="alert">{{ form.lineError(line, 'analytic_set_id') }}</p>
              </td>
              <td>
                <input :value="line.note" type="text" autocomplete="off" class="line-note" data-test="line-note" :aria-label="tr('account_movement.grid.note')"
                       @input="form.setLineNote(line, ($event.target as HTMLInputElement).value)">
              </td>
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" data-test="remove-line" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('account_movement.grid.delete_row')"
                        @click="form.removeLine(line.key)">×</button>
              </td>
            </template>
          </tr>
          </tbody>
        </table>
      </div>
      <div class="total-row">
        <button v-if="!viewOnly" type="button" class="btn" data-test="add-line" @click="form.addLine()">{{ tr('account_movement.grid.add_row') }}</button>
        <span class="totals" :title="tr('account_movement.totals.hint')">
          <span>{{ tr('account_movement.totals.expense') }}: <b data-test="total-expense">{{ form.totals.value.expense }}</b></span>
          <span>{{ tr('account_movement.totals.income') }}: <b data-test="total-income">{{ form.totals.value.income }}</b></span>
          <span>{{ tr('account_movement.totals.saldo') }}: <b data-test="total-saldo">{{ form.totals.value.saldo }}</b></span>
          <span class="mark">{{ form.currency.value?.symbol || form.currency.value?.id || '' }}</span>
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
.movement-form { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 640px; }
.notice { margin: 0; color: var(--text-disabled); }
.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 0 16px; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; margin-top: 6px; }
.grid { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
th.account { width: 26%; }
th.amount { width: 13%; }
th.analyticSet { width: 22%; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
td.del, th.del { width: 32px; }
.line-note { width: 100%; box-sizing: border-box; }
.total-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-top: 4px; }
.totals { display: flex; gap: 16px; margin-left: auto; font-variant-numeric: tabular-nums; }
.mark { color: var(--text-disabled); }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
