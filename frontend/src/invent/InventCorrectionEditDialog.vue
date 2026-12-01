<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {InventJournal} from '@/api/gen/invent'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import CellMark from '@/docform/CellMark.vue'
import DocSums from '@/docform/DocSums.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {useShell} from '@/shell/store'
import {useCorrectionForm} from './correctionForm'

// Редактор журнала корректировки остатков: создание (journal не задан), изменение неразнесенного или просмотр разнесенного.
// Один склад, набор аналитик (необязателен), парные счета излишков и недостач, сумма изменений (со знаком). Строки: номенклатура, количество и сумма
// со знаком «как есть» (минус - недостача), набор аналитик и счет остатка строки; сумма недостачи предлагается по остатку
const props = withDefaults(defineProps<{ journal?: InventJournal }>(), {journal: undefined})
// saved - id журнала после сохранения/разноски/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useCorrectionForm(props.journal)
const {lines, viewOnly, busy, tr, sums} = form
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/разноски; подписи - как у полей и столбцов формы
const report = useFormViolationReport(form, {
  tr, root: formEl,
  captions: {
    header: {date_time: 'invent.field.date_time', analytic_set_id: 'invent.field.analytic_set', location_id: 'invent.field.correction_location', surplus_account_id: 'invent.field.correction_surplus_account', pair_account_id: 'invent.field.correction_deficit_account', amount_sum: 'doc.field.second_amount'},
    line: {item_id: 'invent.grid.item', qty: 'invent.grid.qty', amount: 'invent.grid.amount', analytic_set_id: 'invent.grid.analytic_set'},
  },
})
const currentKey = ref<number | null>(null)

const title = computed(() => tr(viewOnly.value ? 'dialog.invent_correction_edit.title_view' : form.current.value ? 'dialog.invent_correction_edit.title_edit' : 'dialog.invent_correction_edit.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.invent_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('invent.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))
const noneLabel = computed(() => tr('picker.not_set'))

// Кнопки "..." у полей выбора: окно справочника в режиме выбора; после него списки перечитываются
const browse = useBrowse()
const browseAnalyticSet = (): Promise<void> => browse('analyticSets', form.loadAnalyticSets, form.setAnalyticSet, form.analyticSet.value)
const browseLocation = (): Promise<void> => browse('locations', form.loadLocations, form.setLocation)
const browseSurplusAccount = (): Promise<void> => browse('accounts', form.loadAccounts, form.setSurplusAccount)
const browseDeficitAccount = (): Promise<void> => browse('accounts', form.loadAccounts, form.setDeficitAccount)
const browseItem = (line: (typeof lines.value)[number]): Promise<void> => browse('items', form.loadItems, (id) => void form.setItem(line, id))
const browseLineAnalyticSet = (line: (typeof lines.value)[number]): Promise<void> =>
  browse('analyticSets', form.loadAnalyticSets, (id) => form.setLineAnalyticSet(line, id), line.analyticSet)
// Знак валюты журнала у суммы строки
const amountMark = computed(() => form.currencyMark(form.journalCurrency.value))

type Line = (typeof lines.value)[number]
const onQtyInput = (line: Line, e: Event): void => {
  const input = e.target as HTMLInputElement
  form.setQty(line, input.value)
  // значение в поле правится явно: модель может остаться прежней
  if (input.value !== line.qty) input.value = line.qty
}

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await report.run(form.submit, 'save')
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненного журнала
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
  <BaseDialog :title="title" resizable bounds-key="invent_correction_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(1000px, 90vw)"
              default-height="min(640px, 85vh)" @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form ref="formEl" :id="formId" class="invent-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('invent.view_notice') }}</p>
      <FormField v-slot="f" :label="tr('invent.field.date_time')" :error="form.headerError('date_time')">
        <DateTimeField :model-value="form.dateTime.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                       :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('invent.field.date_time')" @update:model-value="form.setDateTime"/>
      </FormField>
      <div class="pair">
      <FormField v-slot="f" :label="tr('invent.field.analytic_set')" :error="form.headerError('analytic_set_id')">
        <span v-if="viewOnly" data-test="analyticSet">{{ form.analyticSetText(form.analyticSet.value) }}</span>
        <PickerSelect v-else :id="f.id" :model-value="form.analyticSet.value" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="analyticSet" @update:model-value="form.setAnalyticSet($event)" @browse="browseAnalyticSet"/>
      </FormField>
      <FormField v-slot="f" :label="tr('invent.field.correction_location')" :error="form.headerError('location_id')" :hint="form.locationHint(form.location.value)">
        <span v-if="viewOnly" data-test="location">{{ form.locationText(form.location.value) }}</span>
        <PickerSelect v-else :id="f.id" :model-value="form.location.value" state-key="location" :options="form.locationChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="location" @update:model-value="form.setLocation($event)" @browse="browseLocation"/>
      </FormField>
      </div>
      <div class="pair">
      <FormField v-slot="f" :label="tr('invent.field.correction_surplus_account')" :error="form.headerError('surplus_account_id')">
        <span v-if="viewOnly" data-test="surplus-account">{{ form.accountText(form.surplusAccount.value) }}</span>
        <PickerSelect v-else :id="f.id" :model-value="form.surplusAccount.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="surplus-account" @update:model-value="form.setSurplusAccount($event)" @browse="browseSurplusAccount"/>
      </FormField>
      <FormField v-slot="f" :label="tr('invent.field.correction_deficit_account')" :error="form.headerError('pair_account_id')">
        <span v-if="viewOnly" data-test="deficit-account">{{ form.accountText(form.deficitAccount.value) }}</span>
        <PickerSelect v-else :id="f.id" :model-value="form.deficitAccount.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="deficit-account" @update:model-value="form.setDeficitAccount($event)" @browse="browseDeficitAccount"/>
      </FormField>
      </div>
      <p v-if="form.pairCurrencyMismatch.value" class="warning" role="status" data-test="pair-currency-notice">{{ tr('invent.correction.pair_currency_notice') }}</p>
      <FormField v-slot="f" :label="tr('invent.field.currency')" :tooltip="tr('invent.tip.currency_location')">
        <input :id="f.id" :value="form.currencyText(form.journalCurrency.value)" type="text" readonly tabindex="-1" data-test="currency">
      </FormField>
      <DocSums :amount-label="tr('doc.field.amount')" :amount-text="form.linesSumText.value" :amount-mark="form.currencyMark(form.journalCurrency.value)"
               :second-label="tr('doc.field.amount_in', {currency: form.secondCurrency.value?.id ?? ''})" :second-text="sums.text.value"
               :second-mark="form.currencyMark(form.secondCurrency.value)" :second-digits="sums.digits.value" :second-error="form.headerError('amount_sum')" :amount-error="sums.visible.value ? undefined : form.headerError('amount_sum')"
               :visible="sums.visible.value" :readonly="viewOnly" :separator="shell.decimalSeparator.value" signed @update:second="form.setAmountSum"/>
      <FormField v-slot="f" :label="tr('invent.field.note')">
        <input :id="f.id" :value="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note" @input="form.setNote(($event.target as HTMLInputElement).value)">
      </FormField>

      <div class="table-wrap grid-wrap">
        <table v-grid-nav class="grid">
          <thead>
          <tr>
            <th>{{ tr('invent.grid.item') }}</th>
            <th class="num">{{ tr('invent.grid.qty') }}</th>
            <th>{{ tr('invent.grid.unit') }}</th>
            <th class="num">{{ tr('invent.grid.amount') }}</th>
            <th class="analyticSet">{{ tr('invent.grid.analytic_set') }}</th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" data-test="line" @focusin="currentKey = line.key">
            <template v-if="viewOnly">
              <td>{{ form.itemText(line.item) }}</td>
              <td class="num">{{ line.qty }}</td>
              <td>{{ form.unitCodeOf(line) }}</td>
              <td class="num"><CellMark :mark="amountMark">{{ line.amount }}</CellMark></td>
              <td data-test="line-analytic-set">{{ form.analyticSetText(line.analyticSet) }}</td>
              <td/>
            </template>
            <template v-else>
              <td>
                <PickerSelect :model-value="line.item" state-key="item" :options="form.itemChoiceList.value" :sources="form.itemSources(line)" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'item_id')" :aria-label="tr('invent.grid.item')" :title="form.lineError(line, 'item_id') || undefined" data-test="item"
                              @open="form.loadItemStocks(line)" @update:model-value="form.setItem(line, $event)" @browse="browseItem(line)"/>
                <p v-if="form.lineError(line, 'item_id')" class="cell-error" role="alert">{{ form.lineError(line, 'item_id') }}</p>
              </td>
              <td>
                <input :value="line.qty" type="text" inputmode="decimal" autocomplete="off" class="qty" data-test="qty" :disabled="line.item === ''"
                       :aria-invalid="!!form.lineError(line, 'qty') || undefined" :aria-label="tr('invent.grid.qty')" :title="form.lineError(line, 'qty') || undefined"
                       @input="onQtyInput(line, $event)">
                <p v-if="form.lineError(line, 'qty')" class="cell-error" role="alert">{{ form.lineError(line, 'qty') }}</p>
              </td>
              <td>{{ form.unitCodeOf(line) }}</td>
              <td v-if="form.amountComputed(line)" class="num computed" data-test="amount-computed" :title="tr('invent.grid.amount_computed_hint')"><CellMark :mark="amountMark">{{ line.amount }}</CellMark></td>
              <td v-else>
                <CellMark :mark="amountMark">
                  <AmountInput :model-value="line.amount" :digits="form.amountDigits.value" :separator="shell.decimalSeparator.value" signed data-test="amount"
                               :invalid="!!form.lineError(line, 'amount')" :aria-label="tr('invent.grid.amount')" @update:model-value="form.setAmount(line, $event)"/>
                </CellMark>
                <p v-if="form.lineError(line, 'amount')" class="cell-error" role="alert">{{ form.lineError(line, 'amount') }}</p>
              </td>
              <td>
                <PickerSelect :model-value="line.analyticSet" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'analytic_set_id')" :aria-label="tr('invent.grid.analytic_set')" :title="form.lineError(line, 'analytic_set_id') || undefined"
                              data-test="line-analytic-set" @update:model-value="form.setLineAnalyticSet(line, $event)" @browse="browseLineAnalyticSet(line)"/>
                <p v-if="form.lineError(line, 'analytic_set_id')" class="cell-error" role="alert">{{ form.lineError(line, 'analytic_set_id') }}</p>
              </td>
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" data-test="remove-line" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('invent.grid.delete_row')"
                        @click="form.removeLine(line.key)">×</button>
              </td>
            </template>
          </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!viewOnly" class="bar">
        <button type="button" class="btn" data-test="add-line" @click="form.addLine()">{{ tr('invent.grid.add_row') }}</button>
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
.invent-form { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 640px; }
.notice { margin: 0; color: var(--text-disabled); }
.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 0 16px; }
.warning { margin: 2px 0; font-weight: 600; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; margin-top: 6px; }
.grid { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
th.analyticSet { width: 22%; }
td.del, th.del { width: 32px; }
.qty { width: 100%; text-align: right; }
td.computed { color: var(--text-disabled); }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
