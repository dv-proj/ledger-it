<script setup lang="ts">
import {computed, ref} from 'vue'
import {vGridNav} from '@/components/gridNav'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useColumnWidths} from '@/table/useColumnWidths'
import type {useContractForm} from './contractForm'
import {REMIND_DAY_MAX, REMIND_PERIODS, type RemindRuleRow} from './remindRules'

// Правила напоминаний договора - общая часть диалогов всех видов: таблица правил (операция, периодичность, день, диапазон уведомления) с изменяемой
// шириной столбцов, Ctrl+F8 удаляет текущую строку. Подсказка вида (например, у договора с поставщиком) - в слоте hint
const props = defineProps<{ form: ReturnType<typeof useContractForm> }>()

const tr = props.form.tr
const rules = props.form.rules
const noneLabel = computed(() => tr('picker.not_set'))
const periodChoices = computed(() => REMIND_PERIODS.map((id) => ({id, label: tr(`contract_remind_period.${id}`)})))
const dayMax = (row: RemindRuleRow): number | undefined => REMIND_DAY_MAX[row.period]
// Строка правил с фокусом: Ctrl+F8 удаляет ее
const currentKey = ref<number | null>(null)

// Столбцы с изменяемой шириной (сохраняется между запусками); столбец удаления фиксированный
const columns = [
  {key: 'operation', defaultWidth: 260, minWidth: 120},
  {key: 'period', defaultWidth: 160, minWidth: 90},
  {key: 'day', defaultWidth: 90, minWidth: 60},
  {key: 'notify', defaultWidth: 110, minWidth: 60},
]
const DEL_WIDTH = 32
const {colStyle, tableStyle, resizerProps} = useColumnWidths('contract_remind_rules', columns)
const gridStyle = computed(() => ({width: `calc(${tableStyle.value.width} + ${DEL_WIDTH}px)`}))

// Ввод диапазона уведомления: только цифры (предварительное ограничение; допустимость проверяет backend)
function onNotifyInput(row: RemindRuleRow, e: Event): void {
  const el = e.target as HTMLInputElement
  const digits = el.value.replace(/\D/g, '')
  if (digits !== el.value) el.value = digits
  rules.setField(row, 'notify_days', digits)
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F8' && e.ctrlKey && currentKey.value !== null) {
    e.preventDefault()
    const row = rules.rows.value.find((r) => r.key === currentKey.value)
    if (row && props.form.ruleLocked(row)) return
    rules.removeRow(currentKey.value)
    currentKey.value = null
  }
}
</script>

<template>
  <div class="remind-rules" data-test="remind-block" @keydown="onKeydown">
    <slot name="hint"/>
    <div class="rules-wrap">
      <table v-grid-nav class="grid" :style="gridStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          <col :style="{width: `${DEL_WIDTH}px`}">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ tr('contract.remind.column.operation') }}<span class="col-resizer" v-bind="resizerProps('operation')"/></th>
          <th class="resizable">{{ tr('contract.remind.column.period') }}<span class="col-resizer" v-bind="resizerProps('period')"/></th>
          <th class="resizable" :title="tr('contract.remind.column.day_hint')">{{ tr('contract.remind.column.day') }}<span class="col-resizer" v-bind="resizerProps('day')"/></th>
          <th class="resizable" :title="tr('contract.remind.column.notify_days_hint')">{{ tr('contract.remind.column.notify_days') }}<span class="col-resizer" v-bind="resizerProps('notify')"/></th>
          <th class="del"/>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in rules.rows.value" :key="row.key" class="rule" data-test="rule" :title="form.ruleLocked(row) ? tr('contract.remind.locked_rule') : undefined"
            @focusin="currentKey = row.key">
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
          <td>
            <!-- Диапазон уведомления - не условие договора: редактируется и у закрытого правила; ввод - только цифры -->
            <input :value="row.notify" type="text" inputmode="numeric" maxlength="3" class="day" :aria-label="tr('contract.remind.column.notify_days')"
                   :aria-invalid="!!rules.rowError(row, 'notify_days') || undefined" data-test="rule-notify" @input="onNotifyInput(row, $event)">
            <p v-if="rules.rowError(row, 'notify_days')" class="cell-error" role="alert">{{ rules.rowError(row, 'notify_days') }}</p>
          </td>
          <td class="del">
            <button v-if="!form.ruleLocked(row)" type="button" class="row-del" tabindex="-1" data-test="remove-rule" :title="hotkeyHint(tr, 'dialog.hint.delete_line', 'Ctrl+F8')" :aria-label="tr('contract.remind.delete_row')"
                    @click="rules.removeRow(row.key)">×</button>
          </td>
        </tr>
        </tbody>
      </table>
    </div>
    <ul v-if="rules.generalErrors.value.length > 0" class="general-error" role="alert" data-test="rule-errors">
      <li v-for="(m, i) in rules.generalErrors.value" :key="i">{{ m }}</li>
    </ul>
  </div>
</template>

<style scoped>
.rules-wrap { overflow-x: auto; }
.grid { table-layout: fixed; border-collapse: collapse; }
.grid th { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.grid th, .grid td { padding: 3px 6px; text-align: left; vertical-align: top; border-bottom: 1px solid var(--border); }
.grid td { overflow: hidden; }
.grid select, .grid .day { width: 100%; }
.cell-error { margin: 2px 0 0; font-size: 12px; color: var(--danger); }
.row-del { border: none; background: transparent; cursor: pointer; color: var(--danger); }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
