<script lang="ts" setup>
import {computed, nextTick, onUnmounted, ref} from 'vue'
import PickerAddRow from './PickerAddRow.vue'
import QuickCreate from './QuickCreate.vue'
import {QuickEntity} from './quickCreate'
import {t} from './i18n'

// Единое поле выбора счёта (в диалогах и в таблицах): выпадающее дерево счетов с кодом (display_code),
// названием и единицей учёта. Счета приходят в порядке дерева с уровнем depth (корень — 0); какие счета
// предлагать, решает вызывающий (передаёт готовый список). Ввод текста фильтрует список по коду и названию.
// Список выводится поверх диалога (Teleport), чтобы его не обрезала прокрутка таблицы.
// Клавиши: ↑/↓ — выбор строки, Enter — выбрать, Escape — закрыть список (не диалог).
// topLevelId — первым пунктом «верхний уровень» с этим id (выбор родителя счёта); noneLabel — первым
// пунктом «счёт не указан» (id '') с этой подписью (необязательный счёт). compact — для ячейки таблицы:
// без рамки, в поле только код. selectable: false (счета-группы) показываются, но выбрать их нельзя.
// v-model — id счёта (int64 как строка API).
interface PickerAccount {
  id: string
  display_code: string
  name: string
  commodity?: string
  depth: number
  selectable?: boolean
}

const props = defineProps<{
  accounts: PickerAccount[]
  topLevelId?: string
  noneLabel?: string
  compact?: boolean
  id?: string
  // Кнопки быстрого добавления в списке; по умолчанию — «Добавить счёт».
  create?: QuickEntity[]
}>()

const model = defineModel<string>({required: true})

const open = ref(false)
const query = ref('')
const active = ref(0)
const trigger = ref<HTMLElement | null>(null)
const popup = ref<HTMLElement | null>(null)
const filterInput = ref<HTMLInputElement | null>(null)
const pos = ref({left: 0, top: 0, width: 0, maxHeight: 0})

// Пункты списка: «верхний уровень» или «не указан» (depth 0, без кода и валюты) и счета.
const items = computed((): PickerAccount[] => {
  if (props.topLevelId !== undefined) {
    return [{id: props.topLevelId, display_code: '', name: t('account.topLevel'), commodity: '', depth: 0}, ...props.accounts]
  }
  if (props.noneLabel !== undefined) return [{id: '', display_code: '', name: props.noneLabel, commodity: '', depth: 0}, ...props.accounts]
  return props.accounts
})

const selected = computed(() => items.value.find(a => a.id === model.value))

// structural — выбор родителя счета: показываются и выбираются все счета.
const structural = computed(() => props.topLevelId !== undefined)

const visible = computed(() => items.value)

// Счета с признаком «есть субсчета» (следующий счет глубже) и «можно выбрать» ; при фильтре —
// только совпавшие.
const rows = computed(() => {
  const list = visible.value.map((a, i) => ({
    account: a,
    parent: (visible.value[i + 1]?.depth ?? 0) > a.depth,
    selectable: structural.value || a.selectable !== false,
  }))
  const q = query.value.trim().toLowerCase()
  if (!q) return list
  return list.filter(r => r.account.display_code.toLowerCase().includes(q) || r.account.name.toLowerCase().includes(q))
})

// selectableIdx — следующая (step 1) или предыдущая (-1) выбираемая строка после from, по кругу.
function selectableIdx(from: number, step: number): number {
  const n = rows.value.length
  for (let k = 1; k <= n; k++) {
    const i = ((from + step * k) % n + n) % n
    if (rows.value[i].selectable) return i
  }
  return from
}

async function show() {
  if (open.value) return
  const r = trigger.value!.getBoundingClientRect()
  const below = window.innerHeight - r.bottom - 8
  const above = r.top - 8
  const maxHeight = Math.min(Math.max(below, above), 420)
  const top = below >= Math.min(maxHeight, 240) ? r.bottom + 2 : r.top - maxHeight - 2
  pos.value = {left: r.left, top, width: Math.max(r.width, 420), maxHeight}
  query.value = ''
  const cur = rows.value.findIndex(row => row.account.id === model.value && row.selectable)
  active.value = cur >= 0 ? cur : Math.max(rows.value.findIndex(row => row.selectable), 0)
  open.value = true
  document.addEventListener('mousedown', onOutside, true)
  await nextTick()
  filterInput.value?.focus()
  scrollToActive()
}

function hide(focusTrigger = true) {
  if (!open.value) return
  open.value = false
  document.removeEventListener('mousedown', onOutside, true)
  if (focusTrigger) trigger.value?.focus()
}

onUnmounted(() => document.removeEventListener('mousedown', onOutside, true))

function onOutside(e: MouseEvent) {
  const target = e.target as Node
  if (!popup.value?.contains(target) && !trigger.value?.contains(target)) hide(false)
}

// Быстрое добавление счёта: диалог создания поверх текущего, новый счёт выбирается.
const creating = ref<QuickEntity | ''>('')
const addEntities = computed(() => props.create ?? ['account' as QuickEntity])

function add(entity: QuickEntity) {
  hide(false)
  creating.value = entity
}

function onCreated(id: string) {
  model.value = id
  creating.value = ''
  nextTick(() => trigger.value?.focus())
}

function choose(id: string) {
  model.value = id
  hide()
}

function scrollToActive() {
  nextTick(() => popup.value?.querySelector('.row.active')?.scrollIntoView({block: 'nearest'}))
}

function onFilterKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    if (rows.value.length) active.value = selectableIdx(active.value, e.key === 'ArrowDown' ? 1 : -1)
    scrollToActive()
  } else if (e.key === 'Enter' && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
    e.preventDefault()
    const row = rows.value[active.value]
    if (row?.selectable) choose(row.account.id)
  } else if (e.key === 'Insert' && addEntities.value.length) {
    e.preventDefault()
    add(addEntities.value[0])
  } else if (e.key === 'Escape') {
    // Escape закрывает только список: до обработчика диалога на document событие не доходит.
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') {
    hide(false)
  }
}

function onFilterInput() {
  active.value = Math.max(rows.value.findIndex(r => r.selectable), 0)
}

function onTriggerKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === ' ' || (e.key === 'Enter' && !e.ctrlKey && !e.metaKey && !e.shiftKey)) {
    e.preventDefault()
    show()
  }
}
</script>

<template>
  <button :id="id" ref="trigger" type="button" :class="['picker', {empty: !selected, compact}]" @click="open ? hide() : show()"
          @keydown="onTriggerKeydown">
    <span v-if="selected && compact" class="code title">{{ selected.display_code }}</span>
    <template v-else-if="selected">
      <span class="code">{{ selected.display_code }}</span>
      <span class="title">{{ selected.name }}</span>
      <span class="currency">{{ selected.commodity }}</span>
    </template>
    <span v-else class="title">{{ t('account.choose') }}</span>
    <span class="caret">▾</span>
  </button>

  <Teleport to="body">
    <div v-if="open" ref="popup" class="popup"
         :style="{left: pos.left + 'px', top: pos.top + 'px', width: pos.width + 'px', maxHeight: pos.maxHeight + 'px'}"
         @keydown.esc.stop>
      <input ref="filterInput" v-model="query" class="filter" :placeholder="t('picker.search')"
             @keydown="onFilterKeydown" @input="onFilterInput"/>
      <div class="list">
        <div v-for="(r, i) in rows" :key="r.account.id"
             :class="['row', {active: i === active, current: r.account.id === model, parent: r.parent, disabled: !r.selectable}]"
             :title="r.selectable ? '' : t('account.groupHint')"
             @mousemove="r.selectable && (active = i)" @mousedown.prevent="r.selectable && choose(r.account.id)">
          <span class="code" :style="{paddingLeft: query.trim() ? 0 : Math.max(r.account.depth - 1, 0) * 1.1 + 'rem'}">
            <span class="node">{{ r.parent ? '▾' : '·' }}</span>{{ r.account.display_code }}
          </span>
          <span class="title">{{ r.account.name }}</span>
          <span class="currency">{{ r.account.commodity }}</span>
        </div>
        <div v-if="!rows.length" class="none">{{ t('picker.empty') }}</div>
      </div>
      <PickerAddRow :entities="addEntities" @add="add"/>
    </div>
  </Teleport>

  <QuickCreate v-if="creating" :entity="creating" @close="creating = ''" @created="onCreated"/>
</template>

<style scoped>
/* В диалоге поле выглядит как остальные поля ввода, в ячейке таблицы (compact) — без рамки. */
.picker {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.45rem 0.7rem;
  background: var(--bg);
  text-align: left;
}

.picker.compact {
  padding: 0.35rem 0.5rem;
  border-color: transparent;
  border-radius: 4px;
  background: transparent;
}

.picker:focus {
  outline: none;
  border-color: var(--accent);
}

.picker .title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picker.empty .title {
  color: var(--muted);
}

.code {
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.currency {
  color: var(--muted);
  font-size: 0.85rem;
}

.caret {
  color: var(--muted);
  font-size: 0.8rem;
}

.popup {
  position: fixed;
  z-index: 200;
  display: flex;
  flex-direction: column;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.25);
}

.filter {
  margin: 0.4rem;
}

/* Колонки общие для всех строк (subgrid), чтобы код, название и валюта шли ровными столбцами. */
.list {
  display: grid;
  grid-template-columns: max-content 1fr max-content;
  align-content: start;
  overflow-y: auto;
  padding-bottom: 0.3rem;
}

.row {
  display: grid;
  grid-column: 1 / -1;
  grid-template-columns: subgrid;
  gap: 1rem;
  padding: 0.2rem 0.6rem;
  cursor: pointer;
}

.row.parent {
  font-weight: 600;
}

.row.disabled {
  color: var(--muted);
  cursor: default;
}

.row.current {
  color: var(--accent);
}

.row.active {
  background: var(--accent);
  color: var(--accent-text);
}

.row.active .currency {
  color: var(--accent-text);
}

.node {
  display: inline-block;
  width: 1rem;
  color: var(--muted);
}

.row.active .node {
  color: var(--accent-text);
}

.none {
  grid-column: 1 / -1;
  padding: 0.4rem 0.6rem;
  color: var(--muted);
}
</style>
