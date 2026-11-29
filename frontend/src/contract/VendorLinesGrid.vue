<script setup lang="ts">
import {computed, ref} from 'vue'
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import PickerSelect, {type PickerOption} from '@/components/PickerSelect.vue'
import type {MessageParams} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import type {VendorGridLine, VendorLines} from './vendorLines'

// Таблица строк ТМЦ договора с поставщиком (шаблон поставки в договоре и изменении условий, строки поставки): ТМЦ (PickerSelect),
// количество, единица, сумма, «сразу в расход» (у услуги недоступно); Ctrl+F8 удаляет текущую строку. readonly - только просмотр
const props = withDefaults(defineProps<{
  lines: VendorLines
  itemChoices: readonly PickerOption[]
  itemText: (id: string) => string
  loadItems: () => Promise<void>
  tr: (key: string, params?: MessageParams) => string
  readonly?: boolean
}>(), {readonly: false})

const shell = useShell()
const browse = useBrowse()
const currentKey = ref<number | null>(null)
// Столбцы с изменяемой шириной (сохраняется между запусками, общая для всех диалогов с этой сеткой); столбец удаления фиксированный
const columns = [
  {key: 'item', defaultWidth: 280, minWidth: 140},
  {key: 'qty', defaultWidth: 110, minWidth: 70},
  {key: 'unit', defaultWidth: 70, minWidth: 50},
  {key: 'amount', defaultWidth: 130, minWidth: 90},
  {key: 'expensed', defaultWidth: 110, minWidth: 60},
]
const DEL_WIDTH = 32
const {colStyle, tableStyle, resizerProps} = useColumnWidths('vendor_lines', columns)
const gridStyle = computed(() => ({width: `calc(${tableStyle.value.width} + ${DEL_WIDTH}px)`}))
const noneLabel = computed(() => props.tr('picker.not_set'))
const rows = computed(() => props.lines.lines.value)

const browseItem = (line: VendorGridLine): Promise<void> => browse('items', props.loadItems, (id) => props.lines.setItem(line, id))

const onQtyInput = (line: VendorGridLine, e: Event): void => {
  const input = e.target as HTMLInputElement
  props.lines.setQty(line, input.value)
  // значение в поле правится явно: модель может остаться прежней
  if (input.value !== line.qty) input.value = line.qty
}

// Ctrl+F8 - удалить текущую строку (событие дальше не идет: у диалога могут быть свои таблицы с тем же сочетанием)
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F8' && e.ctrlKey && !props.readonly && currentKey.value !== null) {
    e.preventDefault()
    e.stopPropagation()
    props.lines.removeLine(currentKey.value)
    currentKey.value = null
  }
}
</script>

<template>
  <div class="vendor-lines" data-test="vendor-lines" @keydown="onKeydown">
    <div class="lines-wrap">
    <table v-grid-nav class="grid" :style="gridStyle">
      <colgroup>
        <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        <col :style="{width: `${DEL_WIDTH}px`}">
      </colgroup>
      <thead>
      <tr>
        <th class="resizable">{{ tr('contract.vendor.grid.item') }}<span class="col-resizer" v-bind="resizerProps('item')"/></th>
        <th class="resizable num">{{ tr('contract.vendor.grid.qty') }}<span class="col-resizer" v-bind="resizerProps('qty')"/></th>
        <th class="resizable">{{ tr('contract.vendor.grid.unit') }}<span class="col-resizer" v-bind="resizerProps('unit')"/></th>
        <th class="resizable num">{{ tr('contract.vendor.grid.amount') }}<span class="col-resizer" v-bind="resizerProps('amount')"/></th>
        <th class="resizable" :title="tr('contract.vendor.grid.expensed_hint')">{{ tr('contract.vendor.grid.expensed') }}<span class="col-resizer" v-bind="resizerProps('expensed')"/></th>
        <th class="del"/>
      </tr>
      </thead>
      <tbody>
      <tr v-for="line in rows" :key="line.key" class="line" data-test="vendor-line" @focusin="currentKey = line.key">
        <template v-if="readonly">
          <td data-test="item">{{ itemText(line.item) }}</td>
          <td class="num" data-test="qty">{{ line.qty }}</td>
          <td>{{ lines.unitCodeOf(line) }}</td>
          <td class="num" data-test="amount">{{ line.amount }}</td>
          <td data-test="expensed">{{ line.expensed ? tr('contract.amend.yes') : '' }}</td>
          <td/>
        </template>
        <template v-else>
          <td>
            <PickerSelect :model-value="line.item" state-key="item" :options="itemChoices" :empty-label="noneLabel" browsable :invalid="!!lines.lineError(line, 'item_id')"
                          :aria-label="tr('contract.vendor.grid.item')" data-test="item" @update:model-value="lines.setItem(line, $event)" @browse="browseItem(line)"/>
            <p v-if="lines.lineError(line, 'item_id')" class="cell-error" role="alert">{{ lines.lineError(line, 'item_id') }}</p>
          </td>
          <td>
            <input :value="line.qty" type="text" inputmode="decimal" autocomplete="off" class="qty" data-test="qty" :disabled="line.item === ''"
                   :aria-invalid="!!lines.lineError(line, 'qty') || undefined" :aria-label="tr('contract.vendor.grid.qty')" @input="onQtyInput(line, $event)">
            <p v-if="lines.lineError(line, 'qty')" class="cell-error" role="alert">{{ lines.lineError(line, 'qty') }}</p>
          </td>
          <td>{{ lines.unitCodeOf(line) }}</td>
          <td>
            <AmountInput :model-value="line.amount" :digits="lines.amountDigits.value" :separator="shell.decimalSeparator.value" data-test="amount"
                         :invalid="!!lines.lineError(line, 'amount')" :aria-label="tr('contract.vendor.grid.amount')" @update:model-value="lines.setAmount(line, $event)"/>
            <p v-if="lines.lineError(line, 'amount')" class="cell-error" role="alert">{{ lines.lineError(line, 'amount') }}</p>
          </td>
          <td class="chk">
            <input type="checkbox" :checked="line.expensed" :disabled="line.item === '' || lines.isService(line)" data-test="expensed" :aria-label="tr('contract.vendor.grid.expensed')"
                   @change="lines.setExpensed(line, ($event.target as HTMLInputElement).checked)">
            <p v-if="lines.lineError(line, 'expensed')" class="cell-error" role="alert">{{ lines.lineError(line, 'expensed') }}</p>
          </td>
          <td class="del">
            <button type="button" class="row-del" tabindex="-1" data-test="remove-line" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')"
                    :aria-label="tr('contract.vendor.grid.delete_row')" @click="lines.removeLine(line.key)">×</button>
          </td>
        </template>
      </tr>
      </tbody>
    </table>
    </div>
    <div v-if="!readonly" class="bar">
      <button type="button" class="btn" data-test="add-line" @click="lines.addLine()">{{ tr('contract.vendor.grid.add_row') }}</button>
    </div>
  </div>
</template>

<style scoped>
.lines-wrap { overflow-x: auto; }
.grid { table-layout: fixed; border-collapse: collapse; }
.grid th { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.grid td { overflow: hidden; }
.grid th, .grid td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
td.chk { text-align: center; }
td.del, th.del { width: 32px; }
.qty { width: 100%; text-align: right; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.bar { display: flex; gap: 8px; margin-top: 4px; }
</style>
