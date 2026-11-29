<script setup lang="ts">
import {computed, nextTick, onMounted} from 'vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {WINDOW_ICONS} from '@/icons/windows'
import {useColumnWidths} from '@/table/useColumnWidths'
import {type EnumCode, enumTitleKey} from './codes'
import {type EnumRow, SORT_ORDER_MAX_LENGTH, useEnumItemsForm} from './enumItemsForm'

// Окно правки перечисления (одно на все перечисления): название и порядок показа строк; строки не добавляются и не удаляются
const props = defineProps<{ code: EnumCode }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const form = useEnumItemsForm(props.code)
const {rows, selectedId, selectedIndex, busy} = form

const title = computed(() => t(enumTitleKey(props.code)))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'code', defaultWidth: 160, minWidth: 40},
  {key: 'label', defaultWidth: 280, minWidth: 40},
  {key: 'sort_order', defaultWidth: 100, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('enum_items', columns)

onMounted(() => void form.load())

const inputValue = (e: Event): string => (e.target as HTMLInputElement).value

// Ограничение ввода порядка: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onSortOrderInput(row: EnumRow, e: Event): void {
  const input = e.target as HTMLInputElement
  form.setSortOrder(row, input.value)
  if (input.value !== row.sortOrder) input.value = row.sortOrder
}

// Перестановка строки; фокус остаётся в том же поле перемещённой строки
async function move(delta: -1 | 1): Promise<void> {
  const active = document.activeElement as HTMLElement | null
  form.moveSelected(delta)
  await nextTick()
  if (active && document.activeElement !== active) active.focus()
}

async function save(): Promise<void> {
  if (busy.value) return
  await form.submit()
}

// Закрытие с несохранёнными изменениями требует подтверждения
async function close(): Promise<void> {
  if (form.dirty.value && !(await dialogs.askConfirm(t('enums.discard.title'), t('enums.discard.text'), t('enums.discard.confirm')))) return
  emit('close')
}

// Горячие клавиши окна: Ctrl+↑/Ctrl+↓ - переместить строку (в том числе из полей), ↑/↓ вне полей - перейти по строкам;
// Ctrl+Enter (сохранить) и Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (dialogs.confirm.value || dialogs.message.value) return
  if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
  const delta = e.key === 'ArrowUp' ? -1 : 1
  if (e.ctrlKey || e.metaKey) {
    e.preventDefault()
    void move(delta)
  } else if (!(e.target instanceof HTMLInputElement)) {
    e.preventDefault()
    form.step(delta)
  }
}
</script>

<template>
  <BaseDialog :title="title" :icon="WINDOW_ICONS.enums" resizable bounds-key="enum_items" initial-focus=".table-wrap" default-width="min(620px, 70vw)"
              default-height="min(480px, 80vh)" submit-on-ctrl-enter @close="close" @submit="save">
    <div class="enum-items" @keydown="onKeydown">
      <div class="table-wrap" tabindex="0">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('enums.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('enums.column.label') }}<span class="col-resizer" v-bind="resizerProps('label')"/></th>
            <th class="resizable num">{{ t('enums.column.sort_order') }}<span class="col-resizer" v-bind="resizerProps('sort_order')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="r in rows" :key="r.id" :class="{selected: r.id === selectedId}" :aria-selected="r.id === selectedId"
              @click="form.select(r.id)" @focusin="form.select(r.id)">
            <td class="code">{{ r.id }}</td>
            <td>
              <input :value="r.label" type="text" autocomplete="off" data-field="label" :aria-label="t('enums.column.label')"
                     :aria-invalid="!!form.error(r.id, 'label') || undefined" @input="form.setLabel(r, inputValue($event))">
              <div v-if="form.error(r.id, 'label')" class="cell-error" role="alert">{{ form.error(r.id, 'label') }}</div>
            </td>
            <td class="num">
              <input :value="r.sortOrder" type="text" inputmode="numeric" autocomplete="off" data-field="sort_order" class="num"
                     :maxlength="SORT_ORDER_MAX_LENGTH" :aria-label="t('enums.column.sort_order')"
                     :aria-invalid="!!form.error(r.id, 'sort_order') || undefined" @input="onSortOrderInput(r, $event)">
              <div v-if="form.error(r.id, 'sort_order')" class="cell-error" role="alert">{{ form.error(r.id, 'sort_order') }}</div>
            </td>
          </tr>
          <tr v-if="rows.length === 0 && form.loaded.value" class="empty">
            <td colspan="3">{{ t('enums.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
      <p v-for="(text, i) in form.generalErrors.value" :key="i" class="general-error" role="alert">{{ text }}</p>
    </div>
    <template #footer>
      <button type="button" class="btn" data-test="up" :title="hotkeyHint(t, 'enums.hint.up', 'Ctrl+↑')" :disabled="selectedIndex <= 0" @click="move(-1)">{{ t('enums.button.up') }}</button>
      <button type="button" class="btn" data-test="down" :title="hotkeyHint(t, 'enums.hint.down', 'Ctrl+↓')" :disabled="selectedIndex < 0 || selectedIndex >= rows.length - 1" @click="move(1)">{{ t('enums.button.down') }}</button>
      <button type="button" class="btn" data-test="save" :title="hotkeyHint(t, 'dialog.hint.save', 'Ctrl+Enter')" :disabled="busy || !form.dirty.value" @click="save">{{ t('dialog.save') }}</button>
      <button type="button" class="btn" data-test="close" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="close">{{ t(form.dirty.value ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.enum-items { flex: 1; min-height: 200px; display: flex; flex-direction: column; gap: 6px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; vertical-align: top; overflow: hidden; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; z-index: 1; white-space: nowrap; background: var(--chrome-bg); }
td.code { white-space: nowrap; text-overflow: ellipsis; }
td input { box-sizing: border-box; width: 100%; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.cell-error, .general-error { color: var(--danger); white-space: normal; }
.general-error { margin: 0; }
</style>
