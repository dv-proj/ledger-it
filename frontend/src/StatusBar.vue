<script lang="ts" setup>
import {computed, onMounted, onUnmounted, ref, watch} from 'vue'
import {errorText, systemApi} from './api'
import {formatToday} from './datefmt'
import {t} from './i18n'

// Строка состояния: путь к файлу БД, версия схемы БД (System.Version) и текущая дата.
// revision растёт при каждом открытии/закрытии БД: тогда версия схемы перечитывается.
const props = defineProps<{ path: string, revision: number, notice?: string }>()

const now = ref(new Date())
const schema = ref('')
const failure = ref('')
let timer = 0

// Дата меняется в полночь, поэтому время обновляется раз в минуту.
onMounted(() => {
  timer = window.setInterval(() => now.value = new Date(), 60_000)
})
onUnmounted(() => window.clearInterval(timer))

async function loadVersion() {
  schema.value = ''
  failure.value = ''
  if (!props.path) return
  try {
    schema.value = String((await systemApi.version()).schema_version)
  } catch (e) {
    failure.value = errorText(e)
  }
}

watch(() => [props.path, props.revision], loadVersion, {immediate: true})

const date = computed(() => formatToday(now.value))
</script>

<template>
  <footer class="statusbar">
    <span class="path" :title="path">{{ path || t('status.noDb') }}</span>
    <span v-if="notice" class="notice" :title="notice">{{ notice }}</span>
    <span v-if="schema" class="schema">{{ t('status.schema', {schema}) }}</span>
    <span v-if="failure" class="failure" :title="failure">{{ failure }}</span>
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

.failure {
  color: var(--danger-text);
}

.date,
.schema {
  white-space: nowrap;
}
</style>
