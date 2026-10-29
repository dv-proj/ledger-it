<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {Account, AccountTreeNode, accountApi, errorText} from './api'
import {baseCode, baseScale, commodityOf, kindName, kinds, loadRefs, scaleOf} from './api/cache'
import AccountDialog from './AccountDialog.vue'
import CloseAccountDialog from './CloseAccountDialog.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import FlagField from './FlagField.vue'
import {formatAmount} from './format'
import Icon from './Icon.vue'
import MoveAccountDialog from './MoveAccountDialog.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'
import {applyTreeDefaults, collapsedIds} from './treeState'

// Вкладка «План счетов»: дерево счетов (Account.Tree) с отступом по depth, сворачиванием групп, остатками
// количества (по scale единицы учёта) и стоимости (по scale базовой валюты). Фильтры «закрытые» и «пустые
// автосчета» (is_auto с нулевыми остатками) действуют на показ; создание, изменение, перенос, закрытие и удаление —
// диалогами через API.
const props = defineProps<{ revision: number }>()

const nodes = ref<AccountTreeNode[]>([])
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const collapsed = collapsedIds
const showClosed = ref(false)
const hideEmptyAuto = ref(true)

type Dialog = '' | 'create' | 'edit' | 'move' | 'close' | 'reopen' | 'delete'
const dialog = ref<Dialog>('')

async function load() {
  error.value = ''
  try {
    await Promise.all([loadRefs(), kinds('account_types').get(), kinds('account_roles').get()])
    nodes.value = (await accountApi.tree({root_id: '0', max_depth: 0})).nodes
    applyTreeDefaults(nodes.value.map(n => ({id: n.account!.id, depth: n.account!.depth, isGroup: n.account!.is_group})))
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, load)

const isEmpty = (n: AccountTreeNode) => n.qty === '0' && n.value === '0'

// Показываемые строки: фильтры и свёрнутые группы (потомки свёрнутой группы идут следом с большей глубиной).
const rows = computed(() => {
  const res: AccountTreeNode[] = []
  let hideBelow = Infinity
  for (const n of nodes.value) {
    const a = n.account!
    if (a.depth > hideBelow) continue
    hideBelow = Infinity
    if (!showClosed.value && a.closed_on !== 0) continue
    if (hideEmptyAuto.value && a.is_auto && isEmpty(n)) continue
    res.push(n)
    if (a.is_group && collapsed.value.has(a.id)) hideBelow = a.depth
  }
  return res
})

const selected = computed(() => nodes.value.find(n => n.account!.id === selectedId.value)?.account)

function toggle(a: Account) {
  const s = new Set(collapsed.value)
  if (!s.delete(a.id)) s.add(a.id)
  collapsed.value = s
}

// Единица учёта для показа количества: у листа своя, у группы — первого листа поддерева.
function commodityIdOf(n: AccountTreeNode): string {
  const a = n.account!
  if (!a.is_group) return a.commodity_id
  const i = nodes.value.indexOf(n)
  for (let k = i + 1; k < nodes.value.length && nodes.value[k].account!.depth > a.depth; k++) {
    if (!nodes.value[k].account!.is_group) return nodes.value[k].account!.commodity_id
  }
  return '0'
}

function qtyText(n: AccountTreeNode): string {
  if (n.account!.is_group && !n.qty_defined) return ''
  const id = commodityIdOf(n)
  return id === '0' ? '' : formatAmount(n.qty, scaleOf(id))
}

const withCode = (v: string) => (baseCode() ? v + ' ' + baseCode() : v)
const valueText = (n: AccountTreeNode) => withCode(formatAmount(n.value, baseScale()))

// Итоги по активам (в базовой валюте): имущество — роль inventory, финансы — остальные активы; суммы по листьям.
const totals = computed(() => {
  let property = 0n
  let finance = 0n
  for (const n of nodes.value) {
    const a = n.account!
    if (a.is_group || a.type !== 'asset') continue
    if (a.role === 'inventory') property += BigInt(n.value)
    else finance += BigInt(n.value)
  }
  const text = (v: bigint) => withCode(formatAmount(v.toString(), baseScale()))
  return [
    {key: 'total', label: t('account.totalAssets'), value: text(property + finance)},
    {key: 'property', label: t('account.totalProperty'), value: text(property)},
    {key: 'finance', label: t('account.totalFinance'), value: text(finance)},
  ]
})
const totalRows = computed(() => totals.value)
const commodityCode = (a: Account) => commodityOf(a.commodity_id)?.code ?? ''

function onKeydown(e: KeyboardEvent) {
  const list = rows.value
  const i = list.findIndex(n => n.account!.id === selectedId.value)
  if ((e.key === 'ArrowRight' || e.key === 'ArrowLeft') && !e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey) {
    // Как в файловых менеджерах: → раскрывает группу, затем уходит в первого потомка; ← сворачивает группу, затем уходит к родителю.
    const a = list[i]?.account
    if (!a) return
    e.preventDefault()
    const open = a.is_group && !collapsed.value.has(a.id)
    if (e.key === 'ArrowRight') {
      if (!a.is_group) return
      if (!open) toggle(a)
      else if (list[i + 1]?.account!.parent_id === a.id) selectedId.value = list[i + 1].account!.id
    } else if (open) {
      toggle(a)
    } else if (list.some(n => n.account!.id === a.parent_id)) {
      selectedId.value = a.parent_id
    }
    return
  }
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
  e.preventDefault()
  const next = list[Math.min(Math.max(i + (e.key === 'ArrowDown' ? 1 : -1), 0), list.length - 1)]
  if (next) selectedId.value = next.account!.id
}

async function reload() {
  dialog.value = ''
  await load()
}

const createParent = computed(() => selected.value?.is_group ? selected.value.id : selected.value?.parent_id ?? '0')
useHotkeys({
  Insert: () => { dialog.value = 'create' },
  F2: () => { if (selected.value) dialog.value = 'edit' },
  Enter: () => { if (selected.value) dialog.value = 'edit' },
  ' ': () => { if (selected.value?.is_group) toggle(selected.value) },
  F6: () => { if (selected.value) dialog.value = 'move' },
  Delete: () => { if (selected.value) dialog.value = 'delete' },
  F5: load,
})
const remove = async () => { await accountApi.delete({id: selectedId.value}) }
const reopen = async () => { await accountApi.reopen({id: selectedId.value}) }
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'create'"><Icon name="plus"/>{{ t('account.create') }}</button>
      <button :disabled="!selected" title="F2" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button :disabled="!selected" title="F6" @click="dialog = 'move'"><Icon name="move"/>{{ t('account.move') }}</button>
      <button v-if="selected && selected.closed_on" @click="dialog = 'reopen'"><Icon name="undo"/>{{ t('account.reopen') }}</button>
      <button v-else :disabled="!selected" @click="dialog = 'close'"><Icon name="check"/>{{ t('account.close') }}</button>
      <button :disabled="!selected" title="Delete" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <span class="sep"></span>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
      <span class="sep"></span>
      <FlagField v-model="showClosed" :label="t('account.showClosed')"/>
      <FlagField v-model="hideEmptyAuto" :label="t('account.hideEmptyAuto')"/>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0" @keydown="onKeydown">
      <table v-if="rows.length" v-col-widths="'accounts'">
        <thead>
        <tr>
          <th data-col="code">{{ t('account.code') }}</th>
          <th data-col="name">{{ t('account.name') }}</th>
          <th data-col="type">{{ t('account.type') }}</th>
          <th data-col="role">{{ t('account.role') }}</th>
          <th data-col="qty" class="num">{{ t('account.qty') }}</th>
          <th data-col="commodity">{{ t('account.commodity') }}</th>
          <th data-col="value" class="num">{{ t('account.value') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in totalRows" :key="r.key" class="total-row">
          <td colspan="2"><span class="twist"></span><span class="group">{{ r.label }}</span></td>
          <td colspan="4"></td>
          <td class="num group">{{ r.value }}</td>
        </tr>
        <tr v-for="n in rows" :key="n.account!.id" :class="{selected: n.account!.id === selectedId}"
            @click="selectedId = n.account!.id" @dblclick="selectedId = n.account!.id; dialog = 'edit'">
          <td>
            <span class="indent" :style="{paddingLeft: n.account!.depth * 1.2 + 'rem'}"></span>
            <span v-if="n.account!.is_group" class="twist" @click.stop="toggle(n.account!)">{{ collapsed.has(n.account!.id) ? '▸' : '▾' }}</span>
            <span v-else class="twist">·</span>
            <span :class="{group: n.account!.is_group, closed: n.account!.closed_on}">{{ n.account!.code }}</span>
          </td>
          <td :class="{group: n.account!.is_group, closed: n.account!.closed_on}">{{ n.account!.name }}</td>
          <td class="muted">{{ kindName('account_types', n.account!.type) }}</td>
          <td class="muted">{{ kindName('account_roles', n.account!.role) }}</td>
          <td class="num">{{ qtyText(n) }}</td>
          <td class="muted">{{ commodityCode(n.account!) }}</td>
          <td class="num">{{ valueText(n) }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('account.empty') }}</p>
    </div>

    <AccountDialog v-if="dialog === 'create'" :parent-id="createParent" @close="dialog = ''" @saved="reload"/>
    <AccountDialog v-if="dialog === 'edit' && selected" :account="selected" @close="dialog = ''" @saved="reload"/>
    <MoveAccountDialog v-if="dialog === 'move' && selected" :account="selected" @close="dialog = ''" @saved="reload"/>
    <CloseAccountDialog v-if="dialog === 'close' && selected" :account="selected" @close="dialog = ''" @saved="reload"/>
    <ConfirmDialog v-if="dialog === 'reopen' && selected" :title="t('account.reopen')" :action="reopen"
                   :message="t('account.reopenConfirm', {name: selected.name})" @close="dialog = ''" @done="reload"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('account.deleteConfirm', {name: selected.name})" @close="dialog = ''" @done="reload"/>
  </div>
</template>

<style scoped>
.total-row {
  background: color-mix(in srgb, var(--border) 35%, transparent);
}

.group {
  font-weight: 600;
}

.closed {
  color: var(--muted);
  text-decoration: line-through;
}

.twist {
  display: inline-block;
  width: 1rem;
  color: var(--muted);
  cursor: pointer;
}

.indent {
  display: inline-block;
}
</style>
