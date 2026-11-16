<script setup lang="ts">
import {nextTick, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import type {Account} from '@/api/gen/ledger'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useAccountsList} from './accountsList'
import {accountCurrencyLabel, formatBalance, isNegative, missingRatesText} from './tree'

const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
const list = useAccountsList()
const {rows, selectedId, isCollapsed} = list

const columns = [
  {key: 'code', defaultWidth: 200, minWidth: 40},
  {key: 'name', defaultWidth: 260, minWidth: 40},
  {key: 'kind', defaultWidth: 140, minWidth: 40},
  {key: 'currency', defaultWidth: 180, minWidth: 40},
  {key: 'balance', defaultWidth: 160, minWidth: 40},
  {key: 'total', defaultWidth: 180, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('accounts', columns)

const tableEl = ref<HTMLElement | null>(null)
const INDENT_PX = 16

const balance = (a: Account): string => formatBalance(a.balance, a.currency, shell.decimalSeparator.value)
const total = (a: Account): string => formatBalance(a.total_balance, a.currency, shell.decimalSeparator.value)
const missingTitle = (a: Account): string => t('accounts.missing_rate.tooltip', {pairs: missingRatesText(a.missing_rates)})

function onKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (list.onKey(e.key)) e.preventDefault()
}

// F5 обновляет данные, пока вкладка показана и поверх нет диалогов
const dialogOpen = (): boolean => dialogs.ratesOpen.value || dialogs.currenciesOpen.value || dialogs.settingsOpen.value || dialogs.createDbOpen.value || dialogs.aboutOpen.value || !!dialogs.message.value || !!dialogs.confirm.value
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key === 'F5' && !dialogOpen()) {
    e.preventDefault()
    void list.reload()
  }
}

// Выбранная строка прокручивается в видимую область
watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

// Курсы и валюты влияют на итоги и символы: после закрытия их окон данные перечитываются
for (const open of [dialogs.ratesOpen, dialogs.currenciesOpen]) {
  watch(open, (isOpen) => {
    if (!isOpen) void list.reload()
  })
}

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
      <button type="button" class="btn" :disabled="list.loading.value" :title="`${t('accounts.refresh')} (F5)`" @click="list.reload()">{{ t('accounts.refresh') }} (F5)</button>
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
          <th class="resizable num">{{ t('accounts.column.balance') }}<span class="col-resizer" v-bind="resizerProps('balance')"/></th>
          <th class="resizable num">{{ t('accounts.column.total') }}<span class="col-resizer" v-bind="resizerProps('total')"/></th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="a in rows" :key="a.id" :class="{selected: a.id === selectedId}" :aria-selected="a.id === selectedId"
            @click="list.select(a.id)" @dblclick="a.has_children && list.toggle(a.id)">
          <td>
            <span class="code" :style="{paddingLeft: `${a.level * INDENT_PX}px`}">
              <button v-if="a.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(a.id)"
                      :aria-label="t(isCollapsed(a.id) ? 'accounts.expand' : 'accounts.collapse')"
                      @click.stop="list.select(a.id); list.toggle(a.id)" @dblclick.stop>{{ isCollapsed(a.id) ? '▸' : '▾' }}</button>
              <span v-else class="toggle"/>{{ a.code }}
            </span>
          </td>
          <td>{{ a.name }}</td>
          <td>{{ a.kind_name }}</td>
          <td>{{ accountCurrencyLabel(a.currency) }}</td>
          <td class="num" :class="{negative: isNegative(a.balance)}">{{ balance(a) }}</td>
          <td v-if="a.missing_rates.length > 0" class="num missing" :title="missingTitle(a)">{{ t('accounts.missing_rate') }}</td>
          <td v-else class="num" :class="{negative: isNegative(a.total_balance)}">{{ total(a) }}</td>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td colspan="6">{{ t('accounts.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.accounts { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.bar { display: flex; gap: 8px; }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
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
</style>
