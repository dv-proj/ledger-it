<script setup lang="ts">
import {nextTick, onMounted, ref, watch} from 'vue'
import {usePick} from '@/catalog/usePick'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useI18n} from '@/i18n'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useAccountsList} from './accountsList'
import {accountCurrencyLabel} from './tree'

// Окно счетов учета в режиме выбора (кнопка "..." у полей выбора счета): Enter и двойной щелчок выбирают счет и закрывают окно.
// Редактирование счетов - во вкладке "Счета учета".
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const list = useAccountsList()
const {rows, selectedId, isCollapsed} = list

const columns = [
  {key: 'code', defaultWidth: 220, minWidth: 40},
  {key: 'name', defaultWidth: 300, minWidth: 40},
  {key: 'currency', defaultWidth: 140, minWidth: 40},
]
const {colStyle, tableStyle, resizerProps} = useColumnWidths('accounts_pick', columns)
const INDENT_PX = 16

const tableEl = ref<HTMLElement | null>(null)
const {chooseSelected, activate} = usePick(() => true, () => selectedId.value, (id) => emit('pick', id), () => undefined)

watch(selectedId, () =>
  nextTick(() => {
    const el = tableEl.value?.querySelector('tr.selected')
    if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
  }),
)

function onKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  } else if (list.onKey(e.key)) {
    e.preventDefault()
  } else if (e.key === 'F5') {
    e.preventDefault()
    void list.reload()
  }
}

onMounted(() => void list.reload())
</script>

<template>
  <BaseDialog :title="t('dialog.accounts.title')" resizable bounds-key="accounts_pick" initial-focus=".table-wrap" default-width="min(720px, 70vw)" default-height="min(520px, 80vh)"
              @close="emit('close')">
    <div class="accounts-pick">
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onKeydown">
        <table :style="tableStyle">
          <colgroup>
            <col v-for="c in columns" :key="c.key" :style="colStyle(c.key)">
          </colgroup>
          <thead>
          <tr>
            <th class="resizable">{{ t('accounts.column.code') }}<span class="col-resizer" v-bind="resizerProps('code')"/></th>
            <th class="resizable">{{ t('accounts.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
            <th class="resizable">{{ t('accounts.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="a in rows" :key="a.id" :class="{selected: a.id === selectedId}" :aria-selected="a.id === selectedId"
              @click="list.select(a.id)" @dblclick="list.select(a.id); activate()">
            <td>
              <span class="code" :style="{paddingLeft: `${a.level * INDENT_PX}px`}">
                <button v-if="a.has_children" type="button" class="toggle" tabindex="-1" :aria-expanded="!isCollapsed(a.id)"
                        :aria-label="t(isCollapsed(a.id) ? 'accounts.expand' : 'accounts.collapse')"
                        @click.stop="list.select(a.id); list.toggle(a.id)" @dblclick.stop>{{ isCollapsed(a.id) ? '▸' : '▾' }}</button>
                <span v-else class="toggle"/>{{ a.code }}
              </span>
            </td>
            <td>{{ a.name }}</td>
            <td>{{ accountCurrencyLabel(a.currency) }}</td>
          </tr>
          <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
            <td :colspan="columns.length">{{ t('accounts.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" :title="`${t('accounts.refresh')} (F5)`" :disabled="list.loading.value" @click="list.reload()">{{ t('accounts.refresh') }} (F5)</button>
      <button type="button" class="btn" data-test="pick" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.accounts-pick { flex: 1; min-height: 200px; display: flex; flex-direction: column; }
table { table-layout: fixed; min-width: 100%; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
.code { display: inline-flex; align-items: center; }
.toggle { display: inline-block; width: 16px; padding: 0; border: 0; background: none; color: inherit; font: inherit; text-align: center; cursor: pointer; }
</style>
