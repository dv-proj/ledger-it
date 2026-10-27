<script lang="ts" setup>
import {computed, ref, watch} from 'vue'
import {autoFormat, datePattern, formatDateNum, parseDateNum, stepAt} from './datefmt'
import {focusNext} from './focusNav'
import {t} from './i18n'

// Основа DateField: текстовое поле, которое показывает дату по шаблону DD.MM.YYYY и разбирает введённый текст
// по нему же. v-model — число API YYYYMMDD, 0 — пусто или не разобралось (текст при этом не трогается, поле
// подсвечивается как ошибочное, ошибку сообщит API). Цифры набираются без разделителей: точки подставляются
// (autoFormat). Backspace у висящего разделителя удаляет и предыдущую цифру. ↑/↓ меняют часть под кареткой,
// Tab/Shift+Tab переходят к следующему/предыдущему полю.
const props = defineProps<{ id?: string, kind?: 'date' }>()
const model = defineModel<number>({required: true})

const input = ref<HTMLInputElement | null>(null)
const picker = ref<HTMLInputElement | null>(null)

const pattern = computed(() => datePattern)
const show = (n: number) => formatDateNum(n)
const parse = (s: string) => parseDateNum(s)

const text = ref(show(model.value))
let prevText = text.value

// Значение, заданное снаружи, и смена шаблона показываются в поле.
watch([model, pattern], () => {
  if (model.value !== parse(text.value) || !text.value) text.value = show(model.value)
  prevText = text.value
})

const invalid = computed(() => text.value.trim() !== '' && parse(text.value) === 0)

function onInput(e: Event) {
  const el = e.target as HTMLInputElement
  const raw = el.value
  const atEnd = (el.selectionStart ?? raw.length) >= raw.length
  const deleting = (e as InputEvent).inputType?.startsWith('delete') ?? false
  if (deleting) {
    // Висящий разделитель удаляется вместе с цифрой перед ним.
    if (atEnd && /^\D$/.test(prevText.slice(-1)) && raw === prevText.slice(0, -1) && /\d$/.test(raw)) text.value = raw.slice(0, -1)
  } else if (atEnd && raw && parse(raw) === 0) {
    // Текст, который уже разбирается (в том числе вставленный с разделителями), не трогаем.
    text.value = autoFormat(raw)
  }
  prevText = text.value
  model.value = parse(text.value)
}

function onBlur() {
  // Разобранное значение показывается в нормализованном виде; неразобранное остается как есть.
  if (!invalid.value) text.value = show(model.value)
  prevText = text.value
}

function onKeydown(e: KeyboardEvent) {
  const el = e.target as HTMLInputElement
  if (e.key === 'Tab' && !e.ctrlKey && !e.altKey && !e.metaKey) {
    if (focusNext(el, e.shiftKey)) e.preventDefault()
  } else if ((e.key === 'ArrowUp' || e.key === 'ArrowDown') && !e.ctrlKey && !e.altKey && !e.metaKey) {
    const r = stepAt(text.value, el.selectionStart ?? 0, e.key === 'ArrowUp' ? 1 : -1)
    if (!r) return
    e.preventDefault()
    text.value = r.text
    prevText = r.text
    model.value = parse(r.text)
    requestAnimationFrame(() => el.setSelectionRange(r.start, r.end))
  }
}

// Календарь: скрытое нативное поле выбора даты (если браузер умеет showPicker).
function toIso(n: number): string {
  const s = String(n).padStart(8, '0')
  return n ? `${s.slice(0, 4)}-${s.slice(4, 6)}-${s.slice(6, 8)}` : ''
}

function openPicker() {
  const p = picker.value
  if (!p) return
  p.value = toIso(model.value)
  try {
    p.showPicker()
  } catch {
    p.focus()
  }
}

function onPicked() {
  const digits = (picker.value?.value ?? '').replace(/\D/g, '')
  if (digits.length !== 8) return
  model.value = Number(digits)
  text.value = show(model.value)
  prevText = text.value
}

defineExpose({focus: () => input.value?.focus()})
</script>

<template>
  <span class="pattern-input">
    <input :id="id" ref="input" v-model="text" :class="{invalid}" :placeholder="pattern" :title="invalid ? t('date.invalid') : ''" autocomplete="off"
           @input="onInput" @blur="onBlur" @keydown="onKeydown"/>
    <button type="button" class="cal" tabindex="-1" @click="openPicker">▾</button>
    <input ref="picker" type="date" class="hidden-picker" tabindex="-1" aria-hidden="true" @change="onPicked"/>
  </span>
</template>

<style scoped>
.pattern-input {
  position: relative;
  display: inline-flex;
  width: 100%;
}

.pattern-input > input:first-child {
  flex: 1;
  min-width: 0;
  padding-right: 1.8rem;
}

.invalid {
  border-color: var(--danger-text);
}

.cal {
  position: absolute;
  right: 0.2rem;
  top: 50%;
  transform: translateY(-50%);
  padding: 0 0.3rem;
  border: none;
  background: none;
  color: var(--muted);
  cursor: pointer;
}

.hidden-picker {
  position: absolute;
  right: 0;
  bottom: 0;
  width: 0;
  height: 0;
  padding: 0;
  border: 0;
  opacity: 0;
  pointer-events: none;
}
</style>
