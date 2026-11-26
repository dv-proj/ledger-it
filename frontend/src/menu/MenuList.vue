<script setup lang="ts">
import {computed, nextTick} from 'vue'
import AppIcon from '@/components/AppIcon.vue'
import {useMenuController} from './controller'
import {isSeparator, type MenuItem, type MenuNode} from './types'

// Рекурсивный список: level 0 - строка меню (menubar), глубже - выпадающие меню
const props = defineProps<{ items: MenuNode[]; level: number }>()

const ctl = useMenuController()
const isBar = props.level === 0
// Если в выпадающем меню есть пункт с иконкой, у всех пунктов есть колонка иконок - подписи выровнены
const hasIcons = computed(() => !isBar && props.items.some((node) => !isSeparator(node) && !!node.icon))

const isOpen = (item: MenuItem) => ctl.openPath.value[props.level] === item.id
const disabled = (item: MenuItem) => item.enabled === false
const roleOf = (item: MenuItem) => {
  if (item.checked === undefined) return 'menuitem'
  return item.kind === 'checkbox' ? 'menuitemcheckbox' : 'menuitemradio'
}
const mark = (item: MenuItem) => (item.checked ? (item.kind === 'checkbox' ? '✓' : '●') : '')

function entries(el: HTMLElement): HTMLElement[] {
  const list = el.closest<HTMLElement>('[role="menu"],[role="menubar"]')
  return list ? [...list.querySelectorAll<HTMLElement>(':scope > .entry > [role^="menuitem"]')] : []
}

function focusSibling(el: HTMLElement, step: number): HTMLElement {
  const all = entries(el)
  const next = all[(all.indexOf(el) + step + all.length) % all.length] ?? el
  next.focus()
  return next
}

// После раскрытия фокус уходит на первый пункт вложенного меню
async function focusFirstChild(el: HTMLElement) {
  await nextTick()
  el.parentElement?.querySelector<HTMLElement>(':scope > [role="menu"] > .entry > [role^="menuitem"]')?.focus()
}

function open(item: MenuItem, el: HTMLElement) {
  ctl.openAt(props.level, item.id)
  void focusFirstChild(el)
}

function onClick(item: MenuItem) {
  if (disabled(item)) return
  if (!item.children) return ctl.activate(item)
  // верхний уровень переключается, вложенные только раскрываются
  ctl.openAt(props.level, isBar && isOpen(item) ? null : item.id)
}

function onHover(item: MenuItem) {
  if (isBar && !ctl.isOpen.value) return
  ctl.openAt(props.level, item.children && !disabled(item) ? item.id : null)
}

function onKeydown(e: KeyboardEvent, item: MenuItem) {
  const el = e.currentTarget as HTMLElement
  const handled = () => e.preventDefault()
  const sideways = (step: number, from: HTMLElement = el) => {
    const next = focusSibling(from, step)
    if (!ctl.isOpen.value || next === from) return
    // при открытом меню соседний пункт с подменю раскрывается, а листовой только получает фокус
    if (next.hasAttribute('aria-haspopup')) next.click()
    else ctl.closeAll()
  }
  switch (e.key) {
    case 'Enter':
    case ' ':
      handled()
      if (item.children) {
        if (!disabled(item)) open(item, el)
      } else ctl.activate(item)
      break
    case 'ArrowDown':
      handled()
      if (isBar && item.children) open(item, el)
      else if (!isBar) focusSibling(el, 1)
      break
    case 'ArrowUp':
      handled()
      if (!isBar) focusSibling(el, -1)
      break
    case 'ArrowRight':
      handled()
      if (isBar) sideways(1)
      else if (item.children && !disabled(item)) open(item, el)
      break
    case 'ArrowLeft':
      handled()
      if (isBar) sideways(-1)
      else {
        // закрыть текущее меню и вернуться на пункт, который его открыл
        const parent = el.closest('.menu')?.parentElement?.querySelector<HTMLElement>(':scope > [role^="menuitem"]')
        if (props.level > 1) ctl.openAt(props.level - 1, null)
        parent?.focus()
        // из меню первого уровня ArrowLeft переходит к предыдущему верхнему пункту
        if (parent && props.level === 1) sideways(-1, parent)
      }
      break
  }
}
</script>

<template>
  <ul :class="isBar ? 'menubar' : 'menu'" :role="isBar ? 'menubar' : 'menu'">
    <template v-for="node in items" :key="node.id">
      <li v-if="isSeparator(node)" class="separator" role="separator"/>
      <li v-else class="entry" role="none">
        <button
          type="button"
          class="item"
          :class="{ open: isOpen(node), disabled: disabled(node) }"
          :role="roleOf(node)"
          :tabindex="isBar ? 0 : -1"
          :aria-haspopup="node.children ? 'menu' : undefined"
          :aria-expanded="node.children ? isOpen(node) : undefined"
          :aria-checked="node.checked"
          :aria-disabled="disabled(node) ? true : undefined"
          @click="onClick(node)"
          @mouseenter="onHover(node)"
          @keydown="onKeydown($event, node)"
        >
          <span class="check" aria-hidden="true">{{ mark(node) }}</span>
          <span v-if="hasIcons" class="icon-slot"><AppIcon v-if="node.icon" :name="node.icon"/></span>
          <span class="label">{{ node.label }}</span>
          <span v-if="node.children && !isBar" class="arrow" aria-hidden="true">▸</span>
        </button>
        <MenuList v-if="node.children && isOpen(node)" :items="node.children" :level="level + 1"/>
      </li>
    </template>
  </ul>
</template>

<style scoped>
ul { list-style: none; margin: 0; padding: 0; }
.menubar { display: flex; }
.entry { position: relative; }
.menu {
  position: absolute; z-index: 100; min-width: 200px; padding: 3px 0;
  background: var(--menu-bg); border: 1px solid var(--border);
  box-shadow: 0 4px 12px var(--shadow);
}
.entry > .menu { top: 100%; left: 0; }
.menu .entry > .menu { top: -4px; left: 100%; }
.item {
  display: flex; align-items: center; gap: 6px; width: 100%; padding: 4px 10px;
  border: 0; background: none; color: inherit; font: inherit; text-align: left; white-space: nowrap;
}
.menubar > .entry > .item { width: auto; }
.item:hover, .item.open, .item:focus-visible { background: var(--hover); }
.item.disabled { color: var(--text-disabled); }
.check { width: 10px; font-size: 8px; }
.menubar > .entry > .item > .check { display: none; }
.icon-slot { display: flex; width: 16px; height: 16px; flex: none; }
.label { flex: 1; }
.arrow { font-size: 10px; margin-left: 12px; }
.separator { height: 1px; margin: 3px 0; background: var(--border); }
</style>
