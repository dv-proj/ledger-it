<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {type Account, InheritedFlag} from '@/api/gen/account'
import AccountDeleteDialog from './AccountDeleteDialog.vue'
import AccountEditDialog from './AccountEditDialog.vue'
import {defaultParentId} from './accountForm'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useAccountsList} from './accountsList'
import {displayMinor, formatBalance, isNegative, missingRatesText} from './tree'
import {currencyCode} from '@/format/refs'
import {openAccountActivityTab} from '@/reports/openTab'

const {t} = useI18n()
const shell = useShell()
const {kindName, kindInverted} = useEnums()
const dialogs = useDialogs()
const list = useAccountsList()
const {rows, selectedId, isCollapsed} = list

const columns = [
  {key: 'code', defaultWidth: 200, minWidth: 40},
  {key: 'name', defaultWidth: 260, minWidth: 40},
  {key: 'kind', defaultWidth: 140, minWidth: 40},
  {key: 'currency', defaultWidth: 180, minWidth: 40},
  {key: 'counterparty', defaultWidth: 150, minWidth: 40},
  {key: 'balance', defaultWidth: 160, minWidth: 40},
  {key: 'total', defaultWidth: 180, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('accounts', columns)

// Редактор открыт: null - закрыт; без account - новый счет с начальными значениями
const editor = ref<{ account?: Account; parentId?: string; currencyId?: string; kindId?: string } | null>(null)

const openNew = (): void => {
  const sel = list.selected.value
  const parentId = defaultParentId(sel)
  const parent = list.accounts.value.find((a) => a.id === parentId)
  // Валюта и вид берутся от родителя, а без него - от выбранного счета
  const basis = parent ?? sel
  editor.value = {parentId, currencyId: basis?.currency?.id, kindId: basis?.kind_id}
}
const openEdit = (): void => {
  const a = list.selected.value
  if (a) editor.value = {account: a}
}
// Отчет «Движение по счету» по выбранному счету
const openActivity = (): void => {
  const a = list.selected.value
  if (a) openAccountActivityTab(a.id)
}
async function onSaved(id: string): Promise<void> {
  editor.value = null
  await list.reload(id)
}

const tableEl = ref<HTMLElement | null>(null)
const INDENT_PX = 16

const shown = (a: Account, minor: string): string => displayMinor(minor, kindInverted(a.kind_id))
const balance = (a: Account): string => formatBalance(shown(a, a.balance), a.currency, shell.decimalSeparator.value)
const total = (a: Account): string => formatBalance(shown(a, a.total_balance), a.currency, shell.decimalSeparator.value)
const missingTitle = (a: Account): string => t('accounts.missing_rate.tooltip', {pairs: missingRatesText(a.missing_rates)})

function onKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  // Enter открывает редактор выбранного счета (как F7); свертывание - пробел и стрелки
  if (e.key === 'Enter') {
    e.preventDefault()
    openEdit()
  } else if (list.onKey(e.key)) e.preventDefault()
}

// Горячие клавиши работают, пока вкладка показана и поверх нет никаких диалогов (включая окна выбора)
const dialogOpen = (): boolean => !!editor.value || !!list.deleting.value || dialogs.anyOpen()
// Горячие клавиши: F2 - новый счет (родитель по умолчанию - как у выбранного, меняется в диалоге), F7 - изменить, F8 - удалить, F5 - обновить
function onWindowKeydown(e: KeyboardEvent): void {
  if (dialogOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'F5') {
    e.preventDefault()
    void list.reload()
  } else if (e.key === 'F2') {
    e.preventDefault()
    openNew()
  } else if (e.key === 'F7') {
    e.preventDefault()
    openEdit()
  } else if (e.key === 'F8') {
    e.preventDefault()
    void list.removeSelected()
  }
}

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// После закрытия редактора или диалога удаления фокус возвращается к таблице
watch([editor, list.deleting], ([e, d]) => {
  if (!e && !d) void nextTick(() => tableEl.value?.focus())
})

// Курсы и валюты влияют на итоги и символы: после закрытия их окон данные перечитываются
for (const open of [dialogs.ratesOpen, dialogs.currenciesOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) void list.reload()
  })
}

// Создание или открытие другой БД при открытой вкладке: компонент не пересоздается, данные нужно перечитать
watch(shell.dbPath, (path) => {
  if (path) void list.reload()
})

onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
  tableEl.value?.focus()
  void list.reload()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onWindowKeydown))
</script>

<template>
  <div class="accounts">
    <div class="bar">
      <button type="button" class="btn" :title="hotkeyHint(t, 'toolbar.hint.account_new', 'F2')" @click="openNew()">{{ t('accounts.button.new') }}</button>
      <button type="button" class="btn" :disabled="!list.selected.value" :title="hotkeyHint(t, 'toolbar.hint.account_edit', 'F7')" @click="openEdit">{{ t('accounts.button.edit') }}</button>
      <button type="button" class="btn" :disabled="!list.selected.value" :title="hotkeyHint(t, 'toolbar.hint.account_delete', 'F8')" @click="list.removeSelected()">{{ t('accounts.button.delete') }}</button>
      <button type="button" class="btn" :disabled="list.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="list.reload()">{{ t('accounts.refresh') }}</button>
      <button type="button" class="btn" data-test="activity" :disabled="!list.selected.value" @click="openActivity">{{ t('accounts.button.activity') }}</button>
    </div>
    <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onKeydown">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('accounts.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
          <th class="resizable">{{ t('accounts.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
          <th class="resizable">{{ t('accounts.column.kind') }}<span class="col-resizer" v-bind="resizerProps('kind')"/></th>
          <th class="resizable">{{ t('accounts.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
          <th class="resizable">{{ t('accounts.column.counterparty') }}<span class="col-resizer" v-bind="resizerProps('counterparty')"/></th>
          <th class="resizable num">{{ t('accounts.column.balance') }}<span class="col-resizer" v-bind="resizerProps('balance')"/></th>
          <th class="resizable num">{{ t('accounts.column.total') }}<span class="col-resizer" v-bind="resizerProps('total')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="a in rows" :key="a.id" :class="{selected: a.id === selectedId}" :aria-selected="a.id === selectedId"
            @click="list.select(a.id)" @dblclick="list.select(a.id); openEdit()">
          <td>
            <span class="code" :style="{paddingLeft: `${a.level * INDENT_PX}px`}">
              <button v-if="a.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(a.id)"
                      :aria-label="t(isCollapsed(a.id) ? 'accounts.expand' : 'accounts.collapse')"
                      @click.stop="list.select(a.id); list.toggle(a.id)" @dblclick.stop>{{ isCollapsed(a.id) ? '▸' : '▾' }}</button>
              <span v-else class="toggle"/>{{ a.code }}
            </span>
          </td>
          <td>{{ a.name }}<span v-if="a.is_virtual" class="virtual" :title="t('accounts.virtual.tooltip')" :aria-label="t('accounts.virtual.tooltip')"> ◌</span></td>
          <td>{{ kindName(a.kind_id) }}</td>
          <td>{{ currencyCode(a.currency) }}</td>
          <td :title="a.counterparty_required === InheritedFlag.INHERITED_FLAG_UNSPECIFIED ? t('accounts.counterparty.inherit') : undefined">{{ t(a.counterparty_required_effective ? 'accounts.counterparty.yes' : 'accounts.counterparty.no') }}</td>
          <td class="num" :class="{negative: isNegative(shown(a, a.balance))}">{{ balance(a) }}</td>
          <td v-if="a.missing_rates.length > 0" class="num missing" :title="missingTitle(a)">{{ t('accounts.missing_rate') }}</td>
          <td v-else class="num" :class="{negative: isNegative(shown(a, a.total_balance))}">{{ total(a) }}</td>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td colspan="7">{{ t('accounts.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>
    <AccountEditDialog v-if="editor" :account="editor.account" :accounts="list.accounts.value" :parent-id="editor.parentId"
                       :currency-id="editor.currencyId" :kind-id="editor.kindId" @close="editor = null" @saved="onSaved"/>
    <AccountDeleteDialog v-if="list.deleting.value" :account="list.deleting.value.account" :usage="list.deleting.value.usage" :accounts="list.accounts.value"
                         @close="list.deleting.value = null" @deleted="list.onDeleted"/>
  </div>
</template>

<style scoped>
.accounts { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.bar { display: flex; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.negative { color: var(--danger); }
.missing { color: var(--text-disabled); font-style: italic; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
.virtual { color: var(--text-disabled); cursor: help; }
</style>
