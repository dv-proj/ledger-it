<script setup lang="ts">
import {onBeforeUnmount, onMounted, ref, useId} from 'vue'
import {useI18n} from '@/i18n'

defineProps<{ title: string }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
const titleId = useId()
const dialog = ref<HTMLElement | null>(null)
let previous: HTMLElement | null = null

const FOCUSABLE = 'button:not([disabled]),[href],input,select,textarea,[tabindex]:not([tabindex="-1"])'

// Фокус уходит внутрь диалога и возвращается при закрытии
onMounted(() => {
  previous = document.activeElement as HTMLElement | null
  const first = dialog.value?.querySelector<HTMLElement>(FOCUSABLE)
  ;(first ?? dialog.value)?.focus()
})
onBeforeUnmount(() => previous?.focus())

function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    emit('close')
  } else if (e.key === 'Tab' && dialog.value) {
    // фокус не выходит за пределы диалога
    const items = [...dialog.value.querySelectorAll<HTMLElement>(FOCUSABLE)]
    const first = items[0]
    const last = items[items.length - 1]
    if (!first || !last) return
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault()
      last.focus()
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault()
      first.focus()
    }
  }
}
</script>

<template>
  <div class="overlay" @keydown="onKeydown" @mousedown.self="emit('close')">
    <div ref="dialog" class="dialog" role="dialog" aria-modal="true" :aria-labelledby="titleId" tabindex="-1">
      <header :id="titleId" class="dialog-title">{{ title }}</header>
      <div class="dialog-body"><slot/></div>
      <footer class="dialog-footer">
        <slot name="footer">
          <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
        </slot>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.overlay { position: fixed; inset: 0; z-index: 200; display: flex; align-items: center; justify-content: center; background: var(--overlay); }
.dialog { min-width: 320px; max-width: 80vw; max-height: 90vh; display: flex; flex-direction: column; background: var(--menu-bg); border: 1px solid var(--border); box-shadow: 0 8px 24px var(--shadow); }
.dialog-title { padding: 8px 12px; font-weight: 600; background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
.dialog-body { flex: 1; min-height: 0; overflow-y: auto; padding: 14px 12px; user-select: text; cursor: auto; }
.dialog-footer { display: flex; justify-content: flex-end; gap: 8px; padding: 8px 12px; }
</style>
