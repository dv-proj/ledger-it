<script setup lang="ts">
import {nextTick, ref} from 'vue'

// Кнопка с выпадающей панелью: панель закрывается по Escape, щелчку вне ее и уходу фокуса; стрелки Вверх/Вниз переходят между элементами панели.
// Атрибуты (data-test, title...) относятся к кнопке; содержимое панели - слот, close закрывает панель и возвращает фокус на кнопку.
defineProps<{ label: string; disabled?: boolean }>()
defineOptions({inheritAttrs: false})

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)

const items = (): HTMLElement[] => [...(panel.value?.querySelectorAll<HTMLElement>('button:not([disabled]), input, [tabindex]') ?? [])]

// Открывает панель и ставит фокус на первый элемент
async function show(): Promise<void> {
  if (open.value) return
  open.value = true
  await nextTick()
  items()[0]?.focus()
}

function close(toTrigger = true): void {
  if (!open.value) return
  open.value = false
  if (toTrigger) trigger.value?.focus()
}

const toggle = (): void => void (open.value ? close() : show())

function onKeydown(e: KeyboardEvent): void {
  if (!open.value) return
  if (e.key === 'Escape') {
    // закрывает только панель, но не диалог или вкладку
    e.preventDefault()
    e.stopPropagation()
    close()
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    const list = items()
    const index = list.indexOf(document.activeElement as HTMLElement)
    const next = e.key === 'ArrowDown' ? index + 1 : index - 1
    list[(next + list.length) % list.length]?.focus()
  }
}

function onFocusout(e: FocusEvent): void {
  if (!root.value?.contains(e.relatedTarget as Node | null)) close(false)
}

defineExpose({show, close})
</script>

<template>
  <div ref="root" class="dropdown" @focusout="onFocusout" @keydown="onKeydown">
    <button v-bind="$attrs" ref="trigger" type="button" class="btn" aria-haspopup="true" :aria-expanded="open" :disabled="disabled" @click="toggle">
      <slot name="label">{{ label }}</slot> <span aria-hidden="true">▾</span>
    </button>
    <div v-if="open" ref="panel" class="dropdown-panel" role="menu">
      <slot :close="close"/>
    </div>
  </div>
</template>

<style scoped>
.dropdown { position: relative; display: inline-block; }
.dropdown-panel { position: absolute; z-index: 200; top: 100%; left: 0; min-width: 100%; display: flex; flex-direction: column; padding: 2px 0; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 4px 12px var(--shadow); }
</style>
