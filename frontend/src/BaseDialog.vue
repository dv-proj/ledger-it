<script lang="ts">
// Открытые диалоги (последний — верхний): диалог, открытый поверх другого (быстрое добавление элемента
// справочника из поля выбора), получает клавиши Escape и Ctrl+Enter один; нижний их не видит.
const stack: symbol[] = []
</script>

<script lang="ts" setup>
import {nextTick, onMounted, onUnmounted, ref} from 'vue'
import {DialogSize, SaveDialogSize} from '../wailsjs/go/desktop/App'
import {t} from './i18n'
import {iconPrefix} from './tabIcons'

// Шаблон модального диалога: заголовок, поля диалога (слот), текст ошибки и кнопки «OK» и «Отмена».
// Поля в слоте раскладываются в две колонки: подпись и поле.
// ok вызывают кнопка «OK» и Ctrl+Enter (Cmd+Enter на macOS); простой Enter форму не отправляет.
// Escape и «Отмена» вызывают cancel; пока busy, кнопки неактивны.
// closeOnly — информационный диалог с одной кнопкой «Закрыть» (она, Escape и Ctrl+Enter вызывают cancel).
// okLabel заменяет подпись «OK»; secondaryLabel добавляет между «Отмена» и «OK» вторую кнопку действия,
// она и Shift+Enter вызывают secondary (при closeOnly она стоит рядом с «Закрыть»). wide — широкий диалог для форм с таблицами,
// full — диалог почти во всю ширину окна (например, операция с таблицами дебета и кредита).
// name — уникальное имя диалога: тогда его размер можно менять мышью (правый нижний угол), а размер
// запоминается (Wails DialogSize/SaveDialogSize, state.json) и восстанавливается при следующем открытии.
const props = defineProps<{
  title: string
  // id вкладки, чей символ ставится перед заголовком (tabIcons.ts)
  icon?: string
  busy?: boolean
  error?: string
  closeOnly?: boolean
  okLabel?: string
  okDisabled?: boolean
  secondaryLabel?: string
  wide?: boolean
  full?: boolean
  name?: string
}>()

const emit = defineEmits<{ ok: [], cancel: [], secondary: [] }>()

const box = ref<HTMLElement | null>(null)
let observer: ResizeObserver | null = null
let timer: ReturnType<typeof setTimeout> | undefined
// dragging — кнопка мыши зажата внутри диалога: только тогда изменение размера считается действием
// пользователя (рост содержимого и программная установка размера не запоминаются).
let dragging = false
const me = Symbol('dialog')
// Элемент, имевший фокус до открытия: после закрытия фокус возвращается ему (иначе, потеряв сфокусированный
// элемент, WebView перестаёт получать клавиши, и hot keys вкладки не работают до клика мышью).
const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null

onMounted(() => {
  stack.push(me)
  document.addEventListener('keydown', onKeydown)
  if (props.name) startResizing()
})
onUnmounted(() => {
  stack.splice(stack.indexOf(me), 1)
  document.removeEventListener('keydown', onKeydown)
  window.removeEventListener('mouseup', onMouseUp, true)
  observer?.disconnect()
  clearTimeout(timer)
  restoreFocus()
})

function restoreFocus() {
  void nextTick(() => {
    // Другой диалог уже открыт поверх (или вместо) этого — фокус его.
    if (stack.length || document.querySelector('.overlay')) return
    const target = opener && opener.isConnected && opener !== document.body ? opener : document.querySelector<HTMLElement>('.table-wrap')
    target?.focus()
  })
}

async function startResizing() {
  try {
    const size = await DialogSize(props.name!)
    const el = box.value
    if (el && size.width > 0 && size.height > 0) {
      el.style.width = Math.min(size.width, window.innerWidth - 32) + 'px'
      el.style.height = Math.min(size.height, window.innerHeight - 32) + 'px'
    }
  } catch {
    // Размер не восстановился (нет привязки Wails или состояния) — остается размер по умолчанию.
  }
  if (!box.value) return
  window.addEventListener('mouseup', onMouseUp, true)
  observer = new ResizeObserver(() => {
    if (!dragging) return
    clearTimeout(timer)
    timer = setTimeout(saveSize, 400)
  })
  observer.observe(box.value)
}

function onMouseUp() {
  dragging = false
}

async function saveSize() {
  const r = box.value?.getBoundingClientRect()
  if (!r || !props.name) return
  try {
    await SaveDialogSize(props.name, Math.round(r.width), Math.round(r.height))
  } catch {
    // Не удалось запомнить размер — диалог работает как обычно.
  }
}

function onKeydown(e: KeyboardEvent) {
  if (stack[stack.length - 1] !== me) return
  if (e.key === 'Escape') {
    cancel()
  } else if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
    e.preventDefault()
    ok()
  } else if (e.key === 'Enter' && e.shiftKey && props.secondaryLabel) {
    e.preventDefault()
    secondary()
  }
}

function secondary() {
  if (!props.busy) emit('secondary')
}

function ok() {
  if (props.closeOnly) cancel()
  else if (!props.busy && !props.okDisabled) emit('ok')
}

function cancel() {
  if (!props.busy) emit('cancel')
}
</script>

<template>
  <div class="overlay">
    <!-- Отправку формы по Enter браузер делает сам; она отключена, ok — только по Ctrl+Enter и кнопке. -->
    <form ref="box" :class="['dialog', {wide, full, resizable: !!name}]" @submit.prevent
          @mousedown.capture="dragging = !!name">
      <h2>{{ iconPrefix(icon) }}{{ title }}</h2>

      <div class="fields">
        <slot/>
      </div>

      <p v-if="error" class="error">{{ error }}</p>

      <div v-if="closeOnly" class="buttons">
        <button v-if="secondaryLabel" type="button" :disabled="busy" title="Shift+Enter" @click="secondary">
          {{ secondaryLabel }}
        </button>
        <button type="button" class="primary" @click="cancel">{{ t('dialog.close') }}</button>
      </div>
      <div v-else class="buttons">
        <button type="button" :disabled="busy" @click="cancel">{{ t('dialog.cancel') }}</button>
        <button v-if="secondaryLabel" type="button" :disabled="busy" title="Shift+Enter" @click="secondary">
          {{ secondaryLabel }}
        </button>
        <button type="button" class="primary" :disabled="busy || okDisabled" title="Ctrl+Enter" @click="ok">
          {{ okLabel ?? t('dialog.ok') }}
        </button>
      </div>
    </form>
  </div>
</template>

<style scoped>
.overlay {
  position: fixed;
  inset: 0;
  z-index: 100;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 1rem;
  background: rgba(0, 0, 0, 0.35);
}

.dialog {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  width: min(40rem, 100%);
  padding: 1.5rem;
  border-radius: 8px;
  background: var(--surface);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.3);
}

.dialog.wide,
.dialog.full {
  width: min(72rem, 100%);
  max-height: 100%;
  overflow-y: auto;
}

.dialog.full {
  width: min(110rem, 100%);
}

/* Диалог с размером, который меняет пользователь: поля прокручиваются, кнопки остаются внизу. */
.dialog.resizable {
  min-width: min(24rem, 100%);
  min-height: 10rem;
  max-width: 100%;
  max-height: 100%;
  overflow: hidden;
  resize: both;
}

.dialog.resizable .fields {
  flex: 1 1 auto;
  min-height: 0;
  overflow: auto;
  align-content: start;
}

h2 {
  margin: 0;
  font-size: 1.25rem;
}

.fields {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0.75rem 1rem;
  align-items: center;
}

.fields :slotted(label) {
  color: var(--muted);
}

.error {
  margin: 0;
  padding: 0.6rem 1rem;
  border-radius: 6px;
  background: var(--danger-bg);
  color: var(--danger-text);
}

.buttons {
  display: flex;
  justify-content: flex-end;
  gap: 0.75rem;
}

.buttons button {
  min-width: 6rem;
}
</style>
