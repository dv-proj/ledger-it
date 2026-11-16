<script setup lang="ts">
import {computed, nextTick, ref, watch} from 'vue'
import {hasSeconds, range, timeParts, withTimePart} from '@/format/calendar'
import type {TimePart} from '@/format/calendar'
import {parseTime} from '@/format/datetime'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {usePopup} from './popup'

// Поле времени: текст в формате времени БД (v-model - именно текст) и выпадающие списки часов, минут и (если формат содержит ss) секунд.
const props = defineProps<{
  id?: string
  ariaLabel?: string
  describedBy?: string
  invalid?: boolean
  disabled?: boolean
  readonly?: boolean
  title?: string
}>()
const model = defineModel<string>({required: true})

const {t} = useI18n()
const shell = useShell()
const root = ref<HTMLElement | null>(null)
const popupEl = ref<HTMLElement | null>(null)
const inputEl = ref<HTMLInputElement | null>(null)
const {open, style, show, hide} = usePopup(root, popupEl)

const locked = computed(() => !!props.disabled || !!props.readonly)
const withSeconds = computed(() => hasSeconds(shell.timeFormat.value))
const parts = computed(() => timeParts(model.value, shell.timeFormat.value))
const valid = computed(() => parseTime(model.value, shell.timeFormat.value) !== undefined)
const columns = computed<{ part: TimePart; label: string; count: number }[]>(() => {
  const list: { part: TimePart; label: string; count: number }[] = [
    {part: 'hours', label: t('timepicker.hours'), count: 24},
    {part: 'minutes', label: t('timepicker.minutes'), count: 60},
  ]
  if (withSeconds.value) list.push({part: 'seconds', label: t('timepicker.seconds'), count: 60})
  return list
})
// Колонка, которой управляют стрелки клавиатуры
const activePart = ref<TimePart>('hours')

function pick(part: TimePart, value: number): void {
  model.value = withTimePart(model.value, shell.timeFormat.value, part, value)
}

// Выбранные значения прокручиваются в видимую область самими списками (без scrollIntoView, чтобы не двигать страницу)
function revealSelected(): void {
  void nextTick(() => {
    popupEl.value?.querySelectorAll<HTMLElement>('.col').forEach((col) => {
      const sel = col.querySelector<HTMLElement>('li.selected')
      if (sel) col.scrollTop = sel.offsetTop - (col.clientHeight - sel.offsetHeight) / 2
    })
  })
}

function openPopup(): void {
  if (locked.value) return
  activePart.value = 'hours'
  show()
  revealSelected()
}

function onArrow(): void {
  if (open.value) hide()
  else openPopup()
}

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'ArrowDown' && e.altKey) {
    e.preventDefault()
    openPopup()
    return
  }
  if (!open.value) return
  const names = columns.value.map((c) => c.part)
  const idx = names.indexOf(activePart.value)
  if (e.key === 'ArrowUp' || e.key === 'ArrowDown' || e.key === 'PageUp' || e.key === 'PageDown') {
    e.preventDefault()
    const col = columns.value[idx]!
    const delta = (e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : e.key === 'PageUp' ? -10 : 10)
    const next = (parts.value[activePart.value] + delta + col.count * 2) % col.count
    pick(activePart.value, next)
    revealSelected()
  } else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
    e.preventDefault()
    activePart.value = names[(idx + (e.key === 'ArrowLeft' ? -1 : 1) + names.length) % names.length]!
  } else if (e.key === 'Enter') {
    e.preventDefault()
    hide()
  } else if (e.key === 'Escape') {
    // закрывает только список времени, но не диалог
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') {
    hide()
  }
}

function onPopupKeydown(e: KeyboardEvent): void {
  if (e.key !== 'Escape') return
  e.stopPropagation()
  hide()
  inputEl.value?.focus()
}

watch(() => shell.timeFormat.value, hide)
</script>

<template>
  <div ref="root" class="time-input" :class="{ invalid }">
    <input :id="id" ref="inputEl" v-model="model" type="text" autocomplete="off" :placeholder="shell.timeFormat.value" :readonly="readonly" :disabled="disabled"
           :aria-label="ariaLabel" :aria-invalid="invalid || undefined" :aria-describedby="describedBy" :aria-expanded="open" aria-haspopup="listbox"
           :title="title" @keydown="onKeydown">
    <button type="button" class="arrow" tabindex="-1" :aria-label="t('timepicker.open')" :title="t('timepicker.open')" :disabled="locked"
            @mousedown.prevent @click="onArrow">
      <svg viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <div v-if="open" ref="popupEl" class="time-popup" role="dialog" :aria-label="t('timepicker.title')" :style="style" @keydown="onPopupKeydown">
        <div v-for="c in columns" :key="c.part" class="col-wrap">
          <div class="col-head">{{ c.label }}</div>
          <ul class="col" :class="{ active: c.part === activePart }" role="listbox" :aria-label="c.label">
            <li v-for="n in range(c.count)" :key="n" role="option" :aria-selected="valid && parts[c.part] === n"
                :class="{ selected: valid && parts[c.part] === n }" @mousedown.prevent @click="pick(c.part, n)">{{ String(n).padStart(2, '0') }}</li>
          </ul>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.time-input { position: relative; display: flex; }
.time-input input { flex: 1; min-width: 0; border-top-right-radius: 0; border-bottom-right-radius: 0; }
.time-input.invalid input { border-color: var(--danger); }
.arrow { display: flex; align-items: center; justify-content: center; width: 22px; padding: 0; color: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-left: 0; border-radius: 0 3px 3px 0; }
.arrow:hover:not(:disabled) { background: var(--hover); }
.arrow:disabled { color: var(--text-disabled); }
</style>

<style>
.time-popup { position: fixed; z-index: 300; display: flex; gap: 4px; padding: 6px; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); user-select: none; }
.time-popup .col-head { padding-bottom: 2px; font-size: 12px; text-align: center; color: var(--text-disabled); }
.time-popup .col { position: relative; width: 48px; height: 180px; margin: 0; padding: 0; overflow-y: auto; list-style: none; border: 1px solid var(--border); }
.time-popup .col.active { border-color: var(--accent); }
.time-popup .col li { padding: 2px 0; text-align: center; cursor: default; }
.time-popup .col li:hover { background: var(--hover); }
.time-popup .col li.selected { background: var(--accent); color: var(--accent-text, #fff); font-weight: 600; }
</style>
