<script setup lang="ts">
import {onBeforeUnmount, onMounted, ref} from 'vue'
import {provideMenuController} from './controller'
import MenuList from './MenuList.vue'
import type {MenuNode} from './types'

defineProps<{ items: MenuNode[]; label?: string }>()

const root = ref<HTMLElement | null>(null)
const ctl = provideMenuController()

// Клик вне меню закрывает всё
function onPointerDown(e: MouseEvent) {
  if (ctl.isOpen.value && !root.value?.contains(e.target as Node)) ctl.closeAll()
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape' || !ctl.isOpen.value) return
  // фокус возвращается на верхний пункт, если он был внутри меню
  const top = root.value?.contains(document.activeElement)
    ? root.value.querySelector<HTMLElement>('.menubar > .entry > .item.open')
    : null
  ctl.closeAll()
  top?.focus()
}

onMounted(() => {
  document.addEventListener('mousedown', onPointerDown)
  document.addEventListener('keydown', onKeydown)
})
onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onPointerDown)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <nav ref="root" class="menu-root" :aria-label="label">
    <MenuList :items="items" :level="0"/>
  </nav>
</template>

<style scoped>
.menu-root { background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
</style>
