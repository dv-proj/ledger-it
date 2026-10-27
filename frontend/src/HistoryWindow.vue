<script lang="ts" setup>
import {computed, nextTick, onMounted, onUnmounted, ref, watch} from 'vue'
import {DialogSize, SaveDialogSize} from '../wailsjs/go/desktop/App'
import {t} from './i18n'
import {clearRpcLog, rpcLog} from './rpcLog'

// Плавающее немодальное окно «История команд»: журнал вызовов JSON-RPC (см. rpcLog.ts). Окно можно двигать за
// заголовок, размер меняется мышью (запоминается как у диалогов), приложение под ним остаётся доступным.
const emit = defineEmits<{ close: [] }>()
const name = 'history'

const box = ref<HTMLElement | null>(null)
const body = ref<HTMLElement | null>(null)
const pos = ref({x: 0, y: 0})
let stick = true
let observer: ResizeObserver | null = null
let timer: ReturnType<typeof setTimeout> | undefined
let resizing = false

const pad = (v: number, n = 2) => String(v).padStart(n, '0')

// Дата-время начала вызова: ГГГГ-ММ-ДД чч:мм:сс.ммм (числовой формат, не зависит от локали).
function stamp(at: number): string {
  const d = new Date(at)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${pad(d.getMilliseconds(), 3)}`
}

// Строки таблицы: JSON без форматирования (raw), одной строкой.
const lines = computed(() => rpcLog.entries.map(e => ({
  n: e.n,
  at: stamp(e.at),
  ms: `${e.ms.toFixed(1)} ms`,
  ok: e.ok,
  req: `${e.method} ${JSON.stringify(e.request)}`,
  res: JSON.stringify(e.response),
})))

function onScroll() {
  const el = body.value
  if (el) stick = el.scrollHeight - el.scrollTop - el.clientHeight < 8
}

function toEnd() {
  void nextTick(() => {
    if (stick && body.value) body.value.scrollTop = body.value.scrollHeight
  })
}

watch(() => rpcLog.entries.length, toEnd)

onMounted(async () => {
  const w = window.innerWidth, h = window.innerHeight
  let width = Math.min(640, w - 32), height = Math.min(480, h - 32)
  try {
    const s = await DialogSize(name)
    if (s.width > 0 && s.height > 0) {
      width = Math.min(s.width, w - 32)
      height = Math.min(s.height, h - 32)
    }
  } catch {
    // Размер по умолчанию.
  }
  const el = box.value
  if (!el) return
  el.style.width = width + 'px'
  el.style.height = height + 'px'
  pos.value = {x: Math.max(0, w - width - 16), y: Math.max(0, h - height - 40)}
  observer = new ResizeObserver(() => {
    if (!resizing) return
    clearTimeout(timer)
    timer = setTimeout(saveSize, 400)
  })
  observer.observe(el)
  window.addEventListener('mouseup', onUp, true)
  stick = true
  toEnd()
})

onUnmounted(() => {
  observer?.disconnect()
  clearTimeout(timer)
  window.removeEventListener('mouseup', onUp, true)
  window.removeEventListener('mousemove', onMove)
  onGripUp()
})

async function saveSize() {
  const r = box.value?.getBoundingClientRect()
  if (!r) return
  try {
    await SaveDialogSize(name, Math.round(r.width), Math.round(r.height))
  } catch {
    // Размер не запомнился — не страшно.
  }
}

let grip: { x: number, y: number, w: number, h: number } | null = null

// Нижняя полоса для изменения размера окна: тянется мышью вправо-вниз.
function onGripDown(e: MouseEvent) {
  const r = box.value?.getBoundingClientRect()
  if (!r) return
  grip = {x: e.clientX, y: e.clientY, w: r.width, h: r.height}
  resizing = true
  window.addEventListener('mousemove', onGripMove)
  window.addEventListener('mouseup', onGripUp, true)
}

function onGripMove(e: MouseEvent) {
  const el = box.value
  if (!grip || !el) return
  const maxW = window.innerWidth - pos.value.x, maxH = window.innerHeight - pos.value.y
  el.style.width = Math.min(Math.max(320, grip.w + e.clientX - grip.x), maxW) + 'px'
  el.style.height = Math.min(Math.max(160, grip.h + e.clientY - grip.y), maxH) + 'px'
}

function onGripUp() {
  grip = null
  window.removeEventListener('mousemove', onGripMove)
  window.removeEventListener('mouseup', onGripUp, true)
}

let drag: { dx: number, dy: number } | null = null

function onDown(e: MouseEvent) {
  drag = {dx: e.clientX - pos.value.x, dy: e.clientY - pos.value.y}
  window.addEventListener('mousemove', onMove)
}

function onMove(e: MouseEvent) {
  if (!drag) return
  const r = box.value?.getBoundingClientRect()
  const maxX = window.innerWidth - (r?.width ?? 0), maxY = window.innerHeight - 24
  pos.value = {x: Math.min(Math.max(0, e.clientX - drag.dx), Math.max(0, maxX)), y: Math.min(Math.max(0, e.clientY - drag.dy), maxY)}
}

function onUp() {
  drag = null
  resizing = false
  window.removeEventListener('mousemove', onMove)
}
</script>

<template>
  <div ref="box" class="history" :style="{left: pos.x + 'px', top: pos.y + 'px'}" @mousedown.capture="resizing = true">
    <header class="bar" @mousedown.stop="onDown">
      <h2>{{ t('history.title') }}</h2>
      <button type="button" @mousedown.stop @click="rpcLog.paused = !rpcLog.paused">
        {{ rpcLog.paused ? t('history.resume') : t('history.pause') }}
      </button>
      <button type="button" @mousedown.stop @click="clearRpcLog">{{ t('history.clear') }}</button>
      <button type="button" @mousedown.stop @click="emit('close')">{{ t('dialog.close') }}</button>
    </header>
    <div ref="body" class="log" @scroll="onScroll">
      <table>
        <thead>
        <tr>
          <th class="c-time">{{ t('history.time') }}</th>
          <th class="c-req">{{ t('history.request') }}</th>
          <th class="c-res">{{ t('history.response') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="l in lines" :key="l.n" :class="{bad: !l.ok}">
          <td class="c-time">{{ l.at }}<br>{{ l.ms }}</td>
          <td class="c-req">{{ l.req }}</td>
          <td class="c-res">{{ l.res }}</td>
        </tr>
        <tr v-if="!lines.length">
          <td colspan="3" class="empty">{{ t('history.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>
    <footer class="grip" @mousedown.stop.prevent="onGripDown"></footer>
  </div>
</template>

<style scoped>
.history {
  position: fixed;
  z-index: 90;
  display: flex;
  flex-direction: column;
  min-width: 20rem;
  min-height: 10rem;
  max-width: 100vw;
  max-height: 100vh;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.3);
}

.bar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.4rem 0.75rem;
  border-bottom: 1px solid var(--border);
  cursor: move;
  user-select: none;
}

h2 {
  flex: 1;
  margin: 0;
  font-size: 1rem;
}

.log {
  flex: 1 1 auto;
  min-height: 0;
  overflow: scroll;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.8rem;
  user-select: text;
  cursor: text;
}

/* Явные полосы прокрутки (иначе в WebKitGTK они прячутся). */
.log::-webkit-scrollbar {
  width: 14px;
  height: 14px;
}

.log::-webkit-scrollbar-track {
  background: var(--surface);
  border: 1px solid var(--border);
}

.log::-webkit-scrollbar-thumb {
  background: var(--muted);
  border: 2px solid var(--surface);
  border-radius: 7px;
}

table {
  border-collapse: separate;
  border-spacing: 0;
}

th, td {
  padding: 0.25rem 0.5rem;
  border-right: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
  text-align: left;
  vertical-align: top;
  white-space: nowrap;
}

th {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--surface);
}

.grip {
  flex: none;
  height: 12px;
  border-top: 1px solid var(--border);
  background: var(--surface);
  cursor: nwse-resize;
}

.bad {
  color: var(--danger-text);
}

.empty {
  color: var(--muted);
}
</style>
