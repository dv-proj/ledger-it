<script setup lang="ts">
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {SalesTable} from '@/api/gen/sales'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DocSums from '@/docform/DocSums.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {useShell} from '@/shell/store'
import {useSalesForm} from './salesForm'

// Редактор продажи: создание (sales не задана), изменение неразнесенной или просмотр разнесенной
const props = withDefaults(defineProps<{ sales?: SalesTable }>(), {sales: undefined})
// saved - id продажи после сохранения/разноски/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useSalesForm(props.sales)
const {lines, viewOnly, busy, tr, sums} = form
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/разноски; подписи - как у полей и столбцов формы
const report = useFormViolationReport(form, {
  tr, root: formEl,
  captions: {
    header: {date_time: 'sales.field.date_time', analytic_set_id: 'sales.field.analytic_set', location_id: 'sales.field.location', account_id: 'sales.field.account', location_amount: 'doc.field.second_amount'},
    line: {item_id: 'sales.grid.item', qty: 'sales.grid.qty', amount: 'sales.grid.amount'},
  },
})
const currentKey = ref<number | null>(null)

const title = computed(() => tr(viewOnly.value ? 'dialog.sales_edit.title_view' : form.current.value ? 'dialog.sales_edit.title_edit' : 'dialog.sales_edit.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.sales_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('sales.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))
const noneLabel = computed(() => tr('picker.not_set'))

// Кнопки "..." у полей выбора: окно справочника в режиме выбора; после него списки перечитываются
const browse = useBrowse()
type Line = (typeof lines.value)[number]
const browseAnalyticSet = (): Promise<void> => browse('analyticSets', form.loadAnalyticSets, (id) => form.setAnalyticSet(id), form.analyticSet.value)
const browseLocation = (): Promise<void> => browse('locations', form.loadLocations, form.setLocation)
const browseHeaderAccount = (): Promise<void> => browse('accounts', form.loadAccounts, form.setAccount)
const browseItem = (line: Line): Promise<void> => browse('items', form.loadItems, (id) => form.setItem(line, id))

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

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненной продажи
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
  <BaseDialog :title="title" resizable bounds-key="sales_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(1000px, 90vw)"
              default-height="min(640px, 85vh)" @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form ref="formEl" :id="formId" class="sales-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('sales.view_notice') }}</p>
      <FormField v-slot="f" :label="tr('sales.field.date_time')" :error="form.headerError('date_time')">
        <DateTimeField :model-value="form.dateTime.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                       :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('sales.field.date_time')" @update:model-value="form.setDateTime"/>
      </FormField>
      <div class="pair">
        <FormField v-slot="f" :label="tr('sales.field.analytic_set')" :error="form.headerError('analytic_set_id')">
          <span v-if="viewOnly" data-test="analyticSet">{{ form.analyticSetText(form.analyticSet.value) }}</span>
          <PickerSelect v-else :id="f.id" :model-value="form.analyticSet.value" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="noneLabel" browsable
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="analyticSet" @update:model-value="form.setAnalyticSet($event)" @browse="browseAnalyticSet"/>
        </FormField>
        <FormField v-slot="f" :label="tr('sales.field.location')" :error="form.headerError('location_id')" :hint="form.locationAccountText.value ? tr('doc.location_account', {account: form.locationAccountText.value}) : undefined">
          <span v-if="viewOnly" data-test="location">{{ form.locationText(form.location.value) }}</span>
          <PickerSelect v-else :id="f.id" :model-value="form.location.value" state-key="location" :options="form.locationChoices.value" :empty-label="noneLabel" browsable
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="location" @update:model-value="form.setLocation($event)" @browse="browseLocation"/>
        </FormField>
      </div>
      <div class="pair">
        <FormField v-slot="f" :label="tr('sales.field.account')" :error="form.headerError('account_id')">
          <span v-if="viewOnly" data-test="account">{{ form.accountText(form.account.value) }}</span>
          <PickerSelect v-else :id="f.id" :model-value="form.account.value" state-key="account" :options="form.accountChoices.value" :empty-label="noneLabel" browsable
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="account" @update:model-value="form.setAccount($event)" @browse="browseHeaderAccount"/>
        </FormField>
        <FormField v-slot="f" :label="tr('sales.field.note')">
          <input :id="f.id" :value="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note" @input="form.setNote(($event.target as HTMLInputElement).value)">
        </FormField>
      </div>
      <DocSums :amount-label="tr('doc.field.amount')" :amount-text="form.linesSumText.value" :amount-mark="form.currencyMark(form.headerCurrency.value)"
               :second-label="tr('doc.field.amount_in', {currency: form.locationCurrency.value?.id ?? ''})" :second-text="sums.text.value"
               :second-mark="form.currencyMark(form.locationCurrency.value)" :second-digits="sums.digits.value" :second-error="form.headerError('location_amount')" :amount-error="sums.visible.value ? undefined : form.headerError('location_amount')"
               :visible="sums.visible.value" :readonly="viewOnly" :separator="shell.decimalSeparator.value" @update:second="form.setLocationAmount"/>

      <div class="table-wrap grid-wrap">
        <table v-grid-nav class="grid">
          <thead>
          <tr>
            <th>{{ tr('sales.grid.item') }}</th>
            <th class="num">{{ tr('sales.grid.qty') }}</th>
            <th>{{ tr('sales.grid.unit') }}</th>
            <th class="num">{{ tr('sales.grid.amount') }}</th>
            <th :title="tr('sales.grid.computed_hint')">{{ tr('sales.grid.account') }}</th>
            <th class="num" :title="tr('sales.grid.computed_hint')">{{ tr('sales.grid.cost') }}</th>
            <th :title="tr('sales.grid.computed_hint')">{{ tr('sales.grid.cost_account') }}</th>
            <th class="del"/>
          </tr>
          </thead>
          <tbody>
          <tr v-for="line in lines" :key="line.key" class="line" data-test="line" @focusin="currentKey = line.key">
            <template v-if="viewOnly">
              <td>{{ form.itemText(line.item) }}</td>
              <td class="num">{{ line.qty }}</td>
              <td>{{ form.unitCodeOf(line) }}</td>
              <td class="num">{{ line.amount }}</td>
              <td data-test="line-account">{{ line.incomeText }}</td>
              <td class="num" data-test="line-cost">{{ line.costText }}</td>
              <td data-test="line-cost-account">{{ line.costAccountText }}</td>
              <td/>
            </template>
            <template v-else>
              <td>
                <PickerSelect :model-value="line.item" state-key="item" :options="form.itemChoiceList.value" :sources="form.itemSources()" :empty-label="noneLabel" browsable
                              :invalid="!!form.lineError(line, 'item_id')" :aria-label="tr('sales.grid.item')" :title="form.lineError(line, 'item_id') || undefined" data-test="item"
                              @open="form.loadItemStocks()" @update:model-value="form.setItem(line, $event)" @browse="browseItem(line)"/>
                <p v-if="form.lineError(line, 'item_id')" class="cell-error" role="alert">{{ form.lineError(line, 'item_id') }}</p>
              </td>
              <td>
                <input :value="line.qty" type="text" inputmode="decimal" autocomplete="off" class="qty" data-test="qty" :disabled="line.item === ''"
                       :aria-invalid="!!form.lineError(line, 'qty') || undefined" :aria-label="tr('sales.grid.qty')" :title="form.lineError(line, 'qty') || undefined"
                       @input="onQtyInput(line, $event)">
                <p v-if="form.lineError(line, 'qty')" class="cell-error" role="alert">{{ form.lineError(line, 'qty') }}</p>
              </td>
              <td>{{ form.unitCodeOf(line) }}</td>
              <td>
                <AmountInput :model-value="line.amount" :digits="form.amountDigits.value" :separator="shell.decimalSeparator.value" data-test="amount"
                             :invalid="!!form.lineError(line, 'amount')" :aria-label="tr('sales.grid.amount')" @update:model-value="form.setAmount(line, $event)"/>
                <p v-if="form.lineError(line, 'amount')" class="cell-error" role="alert">{{ form.lineError(line, 'amount') }}</p>
              </td>
              <td class="computed" data-test="line-account">{{ line.incomeText }}</td>
              <td class="num computed" data-test="line-cost">{{ line.costText }}</td>
              <td class="computed" data-test="line-cost-account">{{ line.costAccountText }}</td>
              <td class="del">
                <button type="button" class="row-del" tabindex="-1" data-test="remove-line" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('sales.grid.delete_row')"
                        @click="form.removeLine(line.key)">×</button>
              </td>
            </template>
          </tr>
          </tbody>
        </table>
      </div>
      <div v-if="!viewOnly" class="bar">
        <button type="button" class="btn" data-test="add-line" @click="form.addLine()">{{ tr('sales.grid.add_row') }}</button>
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
.sales-form { flex: 1; display: flex; flex-direction: column; gap: 4px; min-width: 640px; }
.notice { margin: 0; color: var(--text-disabled); }
.pair { display: grid; grid-template-columns: 1fr 1fr; gap: 0 16px; }
.grid-wrap { flex: 1 1 160px; min-height: 120px; margin-top: 6px; }
.grid { width: 100%; border-collapse: collapse; }
th, td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
td.del, th.del { width: 32px; }
td.computed { color: var(--text-disabled); }
.qty { width: 100%; text-align: right; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
