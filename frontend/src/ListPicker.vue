<script lang="ts" setup>
import {computed, nextTick, onUnmounted, ref} from 'vue'
import PickerAddRow from './PickerAddRow.vue'
import QuickCreate from './QuickCreate.vue'
import {QuickEntity} from './quickCreate'
import {t} from './i18n'

// Основа полей выбора из плоского справочника (единицы учёта, контрагенты и т. п.): выпадающий список с кодом
// и названием, фильтр по набору символов. Список выводится поверх диалога (Teleport); Escape закрывает
// только список. Первым пунктом может идти пустой выбор (emptyLabel).
export interface ListOption {
  value: string | number
  code: string
  title: string
}

const props = defineProps<{
  create?: QuickEntity[]
  options: ListOption[]
  emptyValue: string | number
  placeholder: string
  emptyLabel?: string
  id?: string
  disabled?: boolean
}>()

const model = defineModel<string | number>({required: true})

const open = ref(false)
const query = ref('')
const active = ref(0)
const trigger = ref<HTMLElement | null>(null)
const popup = ref<HTMLElement | null>(null)
const filterInput = ref<HTMLInputElement | null>(null)
const pos = ref({left: 0, top: 0, width: 0, maxHeight: 0})

const selected = computed(() => props.options.find(o => o.value === model.value))

const rows = computed((): ListOption[] => {
  const q = query.value.trim().toLowerCase()
  const list = q ? props.options.filter(o => o.code.toLowerCase().includes(q) || o.title.toLowerCase().includes(q)) : props.options
  return props.emptyLabel && !q ? [{value: props.emptyValue, code: '', title: props.emptyLabel}, ...list] : list
})

async function show() {
  if (open.value) return
  const r = trigger.value!.getBoundingClientRect()
  const below = window.innerHeight - r.bottom - 8
  const above = r.top - 8
  const maxHeight = Math.min(Math.max(below, above), 360)
  const top = below >= Math.min(maxHeight, 200) ? r.bottom + 2 : r.top - maxHeight - 2
  pos.value = {left: r.left, top, width: Math.max(r.width, 300), maxHeight}
  query.value = ''
  active.value = Math.max(rows.value.findIndex(o => o.value === model.value), 0)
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

// Быстрое добавление (props.create): диалог создания поверх текущего, новый элемент выбирается.
const creating = ref<QuickEntity | ''>('')

function add(entity: QuickEntity) {
  hide(false)
  creating.value = entity
}

function onCreated(id: string) {
  model.value = typeof props.emptyValue === 'number' ? Number(id) : id
  creating.value = ''
  nextTick(() => trigger.value?.focus())
}

function choose(value: string | number) {
  model.value = value
  hide()
}

function scrollToActive() {
  nextTick(() => popup.value?.querySelector('.row.active')?.scrollIntoView({block: 'nearest'}))
}

function onFilterKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const n = rows.value.length
    if (n) active.value = (active.value + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
    scrollToActive()
  } else if (e.key === 'Enter' && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
    e.preventDefault()
    const row = rows.value[active.value]
    if (row) choose(row.value)
  } else if (e.key === 'Insert' && props.create?.length) {
    e.preventDefault()
    add(props.create[0])
  } else if (e.key === 'Escape') {
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') {
    hide(false)
  }
}

function onTriggerKeydown(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === ' ' || (e.key === 'Enter' && !e.ctrlKey && !e.metaKey && !e.shiftKey)) {
    e.preventDefault()
    show()
  }
}
</script>

<template>
  <button :id="id" ref="trigger" type="button" :class="['picker', {empty: !selected}]" :disabled="disabled"
          @click="open ? hide() : show()"
          @keydown="onTriggerKeydown">
    <template v-if="selected">
      <span class="code">{{ selected.code }}</span>
      <span class="title">{{ selected.title }}</span>
    </template>
    <span v-else class="title">{{ placeholder }}</span>
    <span class="caret">▾</span>
  </button>

  <Teleport to="body">
    <div v-if="open" ref="popup" class="popup"
         :style="{left: pos.left + 'px', top: pos.top + 'px', width: pos.width + 'px', maxHeight: pos.maxHeight + 'px'}"
         @keydown.esc.stop>
      <input ref="filterInput" v-model="query" class="filter" :placeholder="t('picker.search')"
             @keydown="onFilterKeydown" @input="active = 0"/>
      <div class="list">
        <div v-for="(o, i) in rows" :key="o.value"
             :class="['row', {active: i === active, current: o.value === model}]"
             @mousemove="active = i" @mousedown.prevent="choose(o.value)">
          <span class="code">{{ o.code }}</span>
          <span class="title">{{ o.title }}</span>
        </div>
        <div v-if="!rows.length" class="none">{{ t('picker.none') }}</div>
      </div>
      <PickerAddRow v-if="create?.length" :entities="create" @add="add"/>
    </div>
  </Teleport>

  <QuickCreate v-if="creating" :entity="creating" @close="creating = ''" @created="onCreated"/>
</template>

<style scoped>
.picker {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.45rem 0.7rem;
  background: var(--bg);
  text-align: left;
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

.list {
  display: grid;
  grid-template-columns: max-content 1fr;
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

.row.current {
  color: var(--accent);
}

.row.active {
  background: var(--accent);
  color: var(--accent-text);
}

.none {
  grid-column: 1 / -1;
  padding: 0.4rem 0.6rem;
  color: var(--muted);
}
</style>
