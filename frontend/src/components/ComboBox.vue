<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {useI18n} from '@/i18n'

export interface ComboOption {
  value: string
  // Пояснение рядом со значением (например, название валюты)
  label?: string
}

// Поле ввода с выпадающим списком подсказок и видимой кнопкой-стрелкой; допускает произвольное значение.
// Свой список вместо datalist: в WebKitGTK datalist не показывает стрелку.
const props = defineProps<{
  id?: string
  options: readonly ComboOption[]
  maxlength?: number
  invalid?: boolean
  describedBy?: string
}>()
const model = defineModel<string>({required: true})

const {t} = useI18n()
const listId = useId()
const open = ref(false)
const active = ref(-1)
const root = ref<HTMLElement | null>(null)

const optionId = (i: number): string => `${listId}-${i}`
const activeId = computed(() => (open.value && active.value >= 0 ? optionId(active.value) : undefined))

function show(): void {
  if (props.options.length === 0) return
  open.value = true
  active.value = props.options.findIndex((o) => o.value === model.value)
}

function hide(): void {
  open.value = false
  active.value = -1
}

function pick(option: ComboOption): void {
  model.value = option.value
  hide()
}

function toggle(): void {
  if (open.value) hide()
  else show()
}

function move(step: number): void {
  if (!open.value) {
    show()
    if (active.value >= 0) return
  }
  const count = props.options.length
  if (count === 0) return
  active.value = (active.value + step + count) % count
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    move(1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    move(-1)
  } else if (e.key === 'Escape' && open.value) {
    // закрывает только список, но не диалог
    e.stopPropagation()
    hide()
  } else if (e.key === 'Enter' && open.value && active.value >= 0) {
    e.preventDefault()
    const option = props.options[active.value]
    if (option) pick(option)
  }
}

// Список закрывается, когда фокус уходит из компонента
function onFocusout(e: FocusEvent): void {
  if (!root.value?.contains(e.relatedTarget as Node | null)) hide()
}
</script>

<template>
  <div ref="root" class="combo" :class="{ invalid }" @focusout="onFocusout">
    <input :id="id" v-model="model" type="text" role="combobox" autocomplete="off" :maxlength="maxlength"
           :aria-expanded="open" :aria-controls="listId" :aria-activedescendant="activeId"
           :aria-invalid="invalid || undefined" :aria-describedby="describedBy" @keydown="onKeydown">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('combo.show_list')" :disabled="options.length === 0"
            @mousedown.prevent @click="toggle">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <ul v-show="open" :id="listId" class="list" role="listbox">
      <li v-for="(o, i) in options" :id="optionId(i)" :key="o.value" role="option" :aria-selected="o.value === model"
          :class="{ active: i === active }" @mousedown.prevent="pick(o)">
        <span class="value">{{ o.value }}</span><span v-if="o.label" class="label">{{ o.label }}</span>
      </li>
    </ul>
  </div>
</template>

<style scoped>
.combo { position: relative; display: flex; }
.combo input { flex: 1; min-width: 0; border-top-right-radius: 0; border-bottom-right-radius: 0; }
.combo.invalid input { border-color: var(--danger); }
.arrow { display: flex; align-items: center; justify-content: center; width: 22px; padding: 0; color: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-left: 0; border-radius: 0 3px 3px 0; }
.arrow:hover:not(:disabled) { background: var(--hover); }
.arrow:disabled { color: var(--text-disabled); }
.list { position: absolute; top: 100%; left: 0; right: 0; min-width: 240px; z-index: 10; max-height: 180px; margin: 1px 0 0; padding: 2px 0; overflow-y: auto; list-style: none; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); }
.list li { display: flex; gap: 8px; padding: 2px 8px; }
.list li:hover, .list li.active { background: var(--hover); }
.list li[aria-selected='true'] .value { font-weight: 600; }
.label { overflow: hidden; color: var(--text-disabled); white-space: nowrap; text-overflow: ellipsis; }
</style>
