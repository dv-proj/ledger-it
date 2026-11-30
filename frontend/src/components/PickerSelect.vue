<script setup lang="ts">
import {computed, nextTick, onBeforeUnmount, ref, useId, watch} from 'vue'
import {useI18n} from '@/i18n'
import {usePopup} from './popup'
import {cachedPickerSize, clampSize, loadPickerSize, PICKER_MARGIN, savePickerSize, type PickerSize} from './pickerSize'

export interface PickerOption {
  value: string
  label: string
  // Пояснение рядом с подписью (например, название валюты): участвует в фильтре
  detail?: string
  // Глубина вложенности в дереве: подпись сдвигается отступом
  level?: number
  disabled?: boolean
  // Уникальный ключ строки списка, если один value встречается несколько раз (например, номенклатура на разных счетах); по умолчанию - value
  key?: string
  // Дополнительное значение варианта (например, id счета остатка): уходит в событие select, в модель не попадает
  meta?: string
}

// Источник вариантов в режиме «источники»: вкладка окна выбора со своим списком (например, «По остаткам» и «Справочник»)
export interface PickerSource {
  id: string
  label: string
  options: readonly PickerOption[]
}

// Единый выбор элемента справочника: поле-«селект»; по клику открывается окно с полем фильтра и кнопками в одной строке
// ("..." открывает окно справочника в режиме выбора и показывается только при browsable; "+" создаёт запись и показывается только при addable) и списком вариантов ниже.
// emptyLabel - вариант «не выбрано» (значение '') первой строкой списка.
// Режим «источники» (sources): над списком вкладки, у каждой свой список вариантов (Alt+Влево/Вправо переключает вкладку); options в этом режиме нужны
// для подписи выбранного значения, показывается список активной вкладки. При открытии окна уходит событие open (хост может подгрузить варианты),
// при выборе - select с выбранным вариантом (до обновления модели).
// Окно выводится в body с fixed-позицией, поэтому не обрезается границами диалога и не передаёт клавиши диалогу.
const props = defineProps<{
  id?: string
  options: readonly PickerOption[]
  sources?: readonly PickerSource[]
  emptyLabel?: string
  browsable?: boolean
  addable?: boolean
  invalid?: boolean
  describedBy?: string
  disabled?: boolean
  placeholder?: string
  // Имя сущности: под ним сохраняется размер окна (state.json); без него размер не запоминается
  stateKey?: string
}>()
const emit = defineEmits<{ browse: []; add: []; open: []; select: [option: PickerOption] }>()
// Атрибуты (data-test, title, aria-label...) относятся к кнопке-полю, а не к обертке
defineOptions({inheritAttrs: false})
const model = defineModel<string>({required: true})

const INDENT_PX = 14

interface Entry extends PickerOption {
  // Вариант «не выбрано»
  empty?: boolean
}

const {t} = useI18n()
const listId = useId()
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const popupEl = ref<HTMLElement | null>(null)
const filterEl = ref<HTMLInputElement | null>(null)
const topEl = ref<HTMLElement | null>(null)
const filter = ref('')
const active = ref(-1)
const {open, style, show: showPopup, hide: hidePopup, place} = usePopup(root, popupEl)
// Размер, заданный пользователем (сохранённый или текущий при перетаскивании); null - по умолчанию: ширина поля, высота по содержимому
const size = ref<PickerSize | null>(null)
const resizing = ref(false)
const popupStyle = computed(() => ({
  ...style.value,
  width: `${size.value?.width ?? root.value?.offsetWidth ?? 0}px`,
  ...(size.value ? {height: `${size.value.height}px`} : {}),
}))

// Сохранённый размер с учётом текущего окна приложения
const fitSaved = (s: PickerSize): PickerSize => clampSize(s, window.innerWidth - 2 * PICKER_MARGIN, window.innerHeight - 2 * PICKER_MARGIN)

// Восстанавливает сохранённый размер: из кэша сразу, при первом открытии - после чтения из оболочки
function restoreSize(): void {
  size.value = null
  const key = props.stateKey
  if (!key) return
  const known = cachedPickerSize(key)
  if (known !== undefined) {
    size.value = known ? fitSaved(known) : null
    return
  }
  void loadPickerSize(key).then((loaded) => {
    // Окно могло закрыться или пользователь уже потянул за уголок - его размер важнее
    if (!open.value || size.value || resizing.value || !loaded) return
    size.value = fitSaved(loaded)
    place()
  })
}

let startX = 0
let startY = 0
let startSize: PickerSize = {width: 0, height: 0}
let moved = false

function onGripMove(e: PointerEvent): void {
  const rect = popupEl.value?.getBoundingClientRect()
  const left = rect?.left ?? 0
  const top = rect?.top ?? 0
  const next = clampSize(
    {width: startSize.width + e.clientX - startX, height: startSize.height + e.clientY - startY},
    window.innerWidth - left - PICKER_MARGIN,
    window.innerHeight - top - PICKER_MARGIN,
  )
  if (next.width !== size.value?.width || next.height !== size.value?.height) moved = true
  size.value = next
}
function stopGrip(): void {
  window.removeEventListener('pointermove', onGripMove)
  window.removeEventListener('pointerup', onGripEnd)
  window.removeEventListener('pointercancel', onGripEnd)
}
function onGripEnd(): void {
  stopGrip()
  resizing.value = false
  // Сохранение один раз - когда перетаскивание закончено
  if (moved && size.value && props.stateKey) savePickerSize(props.stateKey, size.value)
  moved = false
}
function onGripDown(e: PointerEvent): void {
  if (e.button !== undefined && e.button !== 0) return
  // Не выделяет текст, не снимает фокус с поля фильтра и не доходит до диалога
  e.preventDefault()
  e.stopPropagation()
  const p = popupEl.value
  if (!p) return
  startX = e.clientX
  startY = e.clientY
  startSize = {width: p.offsetWidth, height: p.offsetHeight}
  moved = false
  resizing.value = true
  window.addEventListener('pointermove', onGripMove)
  window.addEventListener('pointerup', onGripEnd)
  window.addEventListener('pointercancel', onGripEnd)
}
onBeforeUnmount(stopGrip)

const lower = (s: string): string => s.toLocaleLowerCase()

// Активная вкладка режима «источники»: id источника; пусто - первый источник
const sourceId = ref('')
const activeSource = computed(() => props.sources?.find((s) => s.id === sourceId.value) ?? props.sources?.[0])
// Список текущего окна: активный источник либо options
const shownOptions = computed<readonly PickerOption[]>(() => (props.sources ? (activeSource.value?.options ?? []) : props.options))

// Варианты с учётом фильтра: без учёта регистра, по подписи и пояснению; «не выбрано» видно только без фильтра
const entries = computed<Entry[]>(() => {
  const needle = lower(filter.value.trim())
  const found: Entry[] = needle === '' ? [...shownOptions.value] : shownOptions.value.filter((o) => lower(`${o.label} ${o.detail ?? ''}`).includes(needle))
  return needle === '' && props.emptyLabel !== undefined ? [{value: '', label: props.emptyLabel, empty: true}, ...found] : found
})

const current = computed(() => props.options.find((o) => o.value === model.value) ?? props.sources?.flatMap((s) => s.options).find((o) => o.value === model.value))
const shownLabel = computed(() => current.value?.label ?? '')
const shownDetail = computed(() => current.value?.detail ?? '')
// Пока ничего не выбрано: подсказка поля, а без нее подпись варианта «не выбрано»
const emptyText = computed(() => props.placeholder || (model.value === '' ? (props.emptyLabel ?? '') : ''))

const optionId = (i: number): string => `${listId}-${i}`
const activeId = computed(() => (open.value && active.value >= 0 ? optionId(active.value) : undefined))

const enabled = (i: number): boolean => !!entries.value[i] && !entries.value[i]!.disabled

// Первый доступный вариант, начиная с from в направлении step; -1, если таких нет
function nextEnabled(from: number, step: number): number {
  for (let i = from; i >= 0 && i < entries.value.length; i += step) if (enabled(i)) return i
  return -1
}

// initial - первый введённый символ (набор текста на закрытом поле): становится началом фильтра
function show(initial = ''): void {
  if (open.value || props.disabled) return
  filter.value = initial
  restoreSize()
  showPopup()
  sourceId.value = ''
  emit('open')
  const selected = entries.value.findIndex((e) => e.value === model.value && !e.disabled)
  active.value = initial ? nextEnabled(0, 1) : selected >= 0 ? selected : nextEnabled(0, 1)
  void nextTick(() => {
    const input = filterEl.value
    if (input) {
      input.focus()
      // Курсор после введённого символа
      if (initial) input.setSelectionRange(initial.length, initial.length)
    }
    scrollToActive()
  })
}

// Закрывает окно; toTrigger - вернуть фокус на поле (Escape, выбор); при уходе фокуса в другое место он не трогается
function hide(toTrigger = false): void {
  if (!open.value) return
  hidePopup()
  filter.value = ''
  active.value = -1
  if (toTrigger) trigger.value?.focus()
}

// Прокрутка списка к активному варианту
function scrollToActive(): void {
  const el = active.value >= 0 ? document.getElementById(optionId(active.value)) : null
  if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({block: 'nearest'})
}

// При изменении фильтра активным становится первый подходящий вариант
watch(filter, () => {
  active.value = nextEnabled(0, 1)
  void nextTick(scrollToActive)
})

function pick(entry: Entry): void {
  if (entry.disabled) return
  emit('select', entry)
  model.value = entry.value
  hide(true)
}

// Переключение вкладки источника: delta - на сколько вкладок сдвинуться (с зацикливанием)
function selectSource(id: string): void {
  if (!props.sources || id === activeSource.value?.id) return
  sourceId.value = id
  filterEl.value?.focus()
  active.value = nextEnabled(0, 1)
  void nextTick(scrollToActive)
}
function shiftSource(delta: number): void {
  const list = props.sources
  if (!list || list.length < 2) return
  const index = list.findIndex((s) => s.id === activeSource.value?.id)
  selectSource(list[(index + delta + list.length) % list.length]!.id)
}

function move(step: number): void {
  if (entries.value.length === 0) return
  const next = nextEnabled(active.value < 0 ? (step > 0 ? 0 : entries.value.length - 1) : active.value + step, step)
  if (next >= 0) active.value = next
  void nextTick(scrollToActive)
}

// Кнопка "...": окно закрывается, фокус возвращается на поле (его запомнит окно справочника) и хост открывает справочник
function browse(): void {
  hide(true)
  emit('browse')
}

// Кнопка "+": так же, как "...", окно закрывается, фокус возвращается на поле (его вернёт и диалог создания) и хост открывает создание записи
function add(): void {
  hide(true)
  emit('add')
}

function onTriggerKeydown(e: KeyboardEvent): void {
  if (e.ctrlKey || e.metaKey || e.altKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter' || e.key === ' ') {
    e.preventDefault()
    show()
  } else if (e.key.length >= 1 && [...e.key].length === 1 && !e.isComposing) {
    // Печатный символ: окно открывается, символ становится началом фильтра; клавиша не доходит до диалога и вкладок
    e.preventDefault()
    e.stopPropagation()
    show(e.key)
  }
}

// Пробел на кнопке срабатывает как клик при отпускании: без этого окно сразу бы закрылось
function onTriggerKeyup(e: KeyboardEvent): void {
  if (e.key === ' ') e.preventDefault()
}

function onFilterKeydown(e: KeyboardEvent): void {
  if (e.altKey && (e.key === 'ArrowLeft' || e.key === 'ArrowRight') && props.sources) {
    e.preventDefault()
    e.stopPropagation()
    shiftSource(e.key === 'ArrowRight' ? 1 : -1)
  } else if (e.key === 'ArrowDown') {
    e.preventDefault()
    move(1)
  } else if (e.key === 'ArrowUp') {
    e.preventDefault()
    move(-1)
  } else if (e.key === 'Enter') {
    // не вызывает отправку формы и не доходит до диалога
    e.preventDefault()
    e.stopPropagation()
    // Ctrl+Enter (отправка диалога) пока открыто окно выбора ничего не делает
    if (e.ctrlKey || e.metaKey) return
    const entry = entries.value[active.value]
    if (entry) pick(entry)
  } else if (e.key === 'Escape') {
    // закрывает только окно выбора, но не диалог
    e.preventDefault()
    e.stopPropagation()
    hide(true)
  } else if (e.key === 'Tab') {
    const first = topButtons()[0]
    if (!e.shiftKey && first) {
      // Tab из фильтра - на кнопку "..." ("+")
      e.preventDefault()
      first.focus()
      return
    }
    // фокус переходит дальше от поля, а не от закрывающегося окна
    trigger.value?.focus()
    hide()
  }
}

// Кнопки "..." и "+" рядом с фильтром, по порядку
function topButtons(): HTMLButtonElement[] {
  return [...topEl.value?.querySelectorAll<HTMLButtonElement>('button') ?? []]
}

// Клавиши на кнопках "..." и "+": Shift+Tab с первой - в фильтр, Tab с последней - дальше от поля, Escape закрывает окно
function onButtonKeydown(e: KeyboardEvent): void {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    hide(true)
    return
  }
  if (e.key !== 'Tab') return
  const buttons = topButtons()
  const i = buttons.indexOf(e.target as HTMLButtonElement)
  if (e.shiftKey && i === 0) {
    e.preventDefault()
    filterEl.value?.focus()
  } else if (!e.shiftKey && i === buttons.length - 1) {
    trigger.value?.focus()
    hide()
  }
}

// Окно закрывается, когда фокус уходит из поля и окна
function onFocusout(e: FocusEvent): void {
  const to = e.relatedTarget as Node | null
  if (!root.value?.contains(to) && !popupEl.value?.contains(to)) hide()
}

// Нажатие на список и полосу прокрутки не отнимает фокус у поля фильтра
function onPopupMousedown(e: MouseEvent): void {
  if (e.target !== filterEl.value) e.preventDefault()
}

function toggle(): void {
  if (open.value) hide(true)
  else show()
}

defineExpose({focus: (): void => trigger.value?.focus()})
</script>

<template>
  <div ref="root" class="picker" :class="{ invalid }" @focusout="onFocusout">
    <button v-bind="$attrs" :id="id" ref="trigger" type="button" class="picker-field" role="combobox" aria-haspopup="listbox" :aria-expanded="open" :aria-controls="open ? listId : undefined"
            :aria-invalid="invalid || undefined" :aria-describedby="describedBy" :disabled="disabled"
            @click="toggle" @keydown="onTriggerKeydown" @keyup="onTriggerKeyup">
      <span class="picker-text" :class="{ placeholder: !shownLabel }">
        <span class="picker-label">{{ shownLabel || emptyText }}</span><span v-if="shownDetail" class="detail">{{ shownDetail }}</span>
      </span>
      <svg class="picker-arrow" viewBox="0 0 10 6" width="10" height="6" aria-hidden="true"><path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" stroke-width="1.5"/></svg>
    </button>
    <Teleport to="body">
      <div v-if="open" ref="popupEl" class="picker-popup" :class="{ sized: size }" :style="popupStyle" @focusout="onFocusout" @mousedown="onPopupMousedown">
        <div ref="topEl" class="picker-top">
          <input ref="filterEl" v-model="filter" type="text" class="picker-filter" role="searchbox" autocomplete="off" :placeholder="t('picker.filter')" :aria-label="t('picker.filter')"
                 :aria-controls="listId" :aria-activedescendant="activeId" @keydown="onFilterKeydown">
          <button v-if="browsable" type="button" class="picker-browse" data-test="picker-browse" :title="t('picker.browse')" :aria-label="t('picker.browse')" @click="browse" @keydown="onButtonKeydown">...</button>
          <button v-if="addable" type="button" class="picker-add" data-test="picker-add" :title="t('picker.add')" :aria-label="t('picker.add')" @click="add" @keydown="onButtonKeydown">+</button>
        </div>
        <div v-if="sources" class="picker-sources" role="tablist" :aria-label="t('picker.sources')">
          <button v-for="s in sources" :key="s.id" type="button" role="tab" class="picker-source" :class="{active: s.id === activeSource?.id}" :aria-selected="s.id === activeSource?.id"
                  tabindex="-1" :data-test="`picker-source-${s.id}`" @click="selectSource(s.id)">{{ s.label }}</button>
        </div>
        <ul :id="listId" class="picker-list" role="listbox">
          <li v-for="(e, i) in entries" :id="optionId(i)" :key="e.empty ? '' : (e.key ?? e.value)" role="option" :data-value="e.value" :aria-selected="e.value === model" :aria-disabled="e.disabled || undefined"
              :class="{ active: i === active, disabled: e.disabled, empty: e.empty }" :style="e.level ? {paddingLeft: `${8 + e.level * INDENT_PX}px`} : undefined" @click="pick(e)">
            <span class="label">{{ e.label }}</span><span v-if="e.detail" class="detail">{{ e.detail }}</span>
          </li>
          <li v-if="entries.length === 0" class="none" role="presentation">{{ t('picker.nothing_found') }}</li>
        </ul>
        <div class="picker-grip" data-test="picker-grip" aria-hidden="true" @pointerdown="onGripDown"/>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.picker { position: relative; display: flex; min-width: 0; }
.picker-field { flex: 1; display: flex; align-items: center; gap: 6px; min-width: 0; box-sizing: border-box; padding: 3px 6px; color: inherit; font: inherit; text-align: left; background: var(--content-bg); border: 1px solid var(--border); border-radius: 3px; }
.picker.invalid .picker-field { border-color: var(--danger); }
.picker-field:disabled { color: var(--text-disabled); }
.picker-text { flex: 1; min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; min-height: 1.4em; }
.picker-text.placeholder { color: var(--text-disabled); font-style: italic; }
.picker-arrow { flex: none; }
.picker-text .detail { margin-left: 8px; color: var(--text-disabled); }
</style>

<style>
.picker-popup { position: fixed; overflow: hidden; box-sizing: border-box; min-width: 260px; z-index: 300; display: flex; flex-direction: column; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); }
.picker-top { display: flex; align-items: stretch; gap: 4px; padding: 4px; border-bottom: 1px solid var(--border); }
.picker-filter { flex: 1; min-width: 0; }
.picker-browse, .picker-add { flex: none; min-width: 28px; padding: 0 6px; color: inherit; font: inherit; background: var(--chrome-bg); border: 1px solid var(--border); border-radius: 3px; }
.picker-browse:hover, .picker-add:hover { background: var(--hover); }
.picker-sources { display: flex; gap: 2px; padding: 4px 4px 0; border-bottom: 1px solid var(--border); }
.picker-source { padding: 2px 10px; color: inherit; font: inherit; background: transparent; border: 1px solid transparent; border-bottom: none; border-radius: 3px 3px 0 0; cursor: pointer; }
.picker-source:hover { background: var(--hover); }
.picker-source.active { font-weight: 600; background: var(--chrome-bg); border-color: var(--border); }
.picker-popup.sized .picker-list { flex: 1; min-height: 0; max-height: none; }
.picker-grip { position: absolute; right: 0; bottom: 0; z-index: 1; width: 14px; height: 14px; cursor: nwse-resize; touch-action: none; background: linear-gradient(135deg, transparent 50%, var(--border) 50%, var(--border) 60%, transparent 60%, transparent 75%, var(--border) 75%, var(--border) 85%, transparent 85%); }
.picker-list { max-height: 200px; margin: 0; padding: 2px 0; overflow-y: auto; list-style: none; }
.picker-list li { display: flex; gap: 8px; padding: 2px 8px; }
.picker-list li:not(.none):not(.disabled):hover, .picker-list li.active { background: var(--hover); }
.picker-list li[aria-selected='true'] .label { font-weight: 600; }
.picker-list li.empty .label { color: var(--text-disabled); font-style: italic; }
.picker-list li.disabled { color: var(--text-disabled); }
.picker-list li.none { color: var(--text-disabled); font-style: italic; }
.picker-list .label { white-space: nowrap; }
.picker-list .detail { overflow: hidden; margin-left: 0; color: var(--text-disabled); white-space: nowrap; text-overflow: ellipsis; }
</style>
