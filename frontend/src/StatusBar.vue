<script lang="ts" setup>
import {computed, onMounted, onUnmounted, ref} from 'vue'
import {locale, t} from './i18n'

// Строка состояния: путь к файлу БД, сообщение и текущая дата.
defineProps<{ path: string, notice?: string }>()

const now = ref(new Date())
let timer = 0

// Дата меняется в полночь, поэтому время обновляется раз в минуту.
onMounted(() => {
  timer = window.setInterval(() => now.value = new Date(), 60_000)
})
onUnmounted(() => window.clearInterval(timer))

const date = computed(() => now.value.toLocaleDateString(locale()))
</script>

<template>
  <footer class="statusbar">
    <span class="path" :title="path">{{ path || t('status.noDb') }}</span>
    <span v-if="notice" class="notice" :title="notice">{{ notice }}</span>
    <span class="date">{{ date }}</span>
  </footer>
</template>

<style scoped>
.statusbar {
  display: flex;
  gap: 1rem;
  align-items: center;
  padding: 0.25rem 0.75rem;
  border-top: 1px solid var(--border);
  background: var(--surface);
  color: var(--muted);
  font-size: 0.8rem;
}

.path {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: ui-monospace, monospace;
}

.notice {
  max-width: 40%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.date {
  white-space: nowrap;
}
</style>
