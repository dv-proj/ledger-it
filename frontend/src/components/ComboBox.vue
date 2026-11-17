<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {useI18n} from '@/i18n'
import {usePopup} from './popup'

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
  disabled?: boolean
  placeholder?: string
}>()
const model = defineModel<string>({required: true})

const {t} = useI18n()
const listId = useId()
const active = ref(-1)
const root = ref<HTMLElement | null>(null)
const listEl = ref<HTMLElement | null>(null)
// Список выводится в body с fixed-позицией, поэтому не обрезается границами диалога
const {open, style, show: showPopup, hide: hidePopup} = usePopup(root, listEl)
const listStyle = computed(() => ({...style.value, width: `${root.value?.offsetWidth ?? 0}px`}))

const optionId = (i: number): string => `${listId}-${i}`
const activeId = computed(() => (open.value && active.value >= 0 ? optionId(active.value) : undefined))

function show(): void {
  if (props.options.length === 0) return
  showPopup()
  active.value = props.options.findIndex((o) => o.value === model.value)
}

function hide(): void {
  hidePopup()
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
    <input :id="id" v-model="model" type="text" role="combobox" autocomplete="off" :maxlength="maxlength" :disabled="disabled" :placeholder="placeholder"
           :aria-expanded="open" :aria-controls="listId" :aria-activedescendant="activeId"
           :aria-invalid="invalid || undefined" :aria-describedby="describedBy" @keydown="onKeydown">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('combo.show_list')" :disabled="disabled || options.length === 0"
            @mousedown.prevent @click="toggle">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <ul v-if="open" :id="listId" ref="listEl" class="combo-list" role="listbox" :style="listStyle">
        <li v-for="(o, i) in options" :id="optionId(i)" :key="o.value" role="option" :aria-selected="o.value === model"
            :class="{ active: i === active }" @mousedown.prevent="pick(o)">
          <span class="value">{{ o.value }}</span><span v-if="o.label" class="label">{{ o.label }}</span>
        </li>
      </ul>
    </Teleport>
  </div>
</template>

<style scoped>
.combo { position: relative; display: flex; }
.combo input { flex: 1; min-width: 0; border-top-right-radius: 0; border-bottom-right-radius: 0; }
.combo.invalid input { border-color: var(--danger); }
.combo input::placeholder { color: var(--text-disabled); font-style: italic; }
.arrow { display: flex; align-items: center; justify-content: center; width: 22px; padding: 0; color: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-left: 0; border-radius: 0 3px 3px 0; }
.arrow:hover:not(:disabled) { background: var(--hover); }
.arrow:disabled { color: var(--text-disabled); }
</style>

<style>
.combo-list { position: fixed; box-sizing: border-box; min-width: 240px; z-index: 300; max-height: 180px; margin: 0; padding: 2px 0; overflow-y: auto; list-style: none; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); }
.combo-list li { display: flex; gap: 8px; padding: 2px 8px; }
.combo-list li:hover, .combo-list li.active { background: var(--hover); }
.combo-list li[aria-selected='true'] .value { font-weight: 600; }
.combo-list .label { overflow: hidden; color: var(--text-disabled); white-space: nowrap; text-overflow: ellipsis; }
</style>
