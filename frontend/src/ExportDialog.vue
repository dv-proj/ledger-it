<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {ChooseExportPath, DocumentsDir, LastExportPath, SaveLastExportPath} from '../wailsjs/go/desktop/App'
import {errorText, exportApi, Period, periodApi, transactionApi} from './api'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import FlagField from './FlagField.vue'
import {formatDate} from './format'
import {t} from './i18n'

// Экспорт данных (Export.Export): формат, период, путь файла (пишет сервер) и флаг zip. Диапазон, формат и путь
// проверяет API. Запоминаются только формат и флаг zip.
const emit = defineEmits<{ close: [], done: [message: string] }>()

const formats = ['json', 'csv', 'ods']
const storeKey = 'export.prefs'

// Сохранённые предпочтения; любая ошибка хранилища игнорируется.
function loadPrefs(): { format: string, zip: boolean } {
  try {
    const p = JSON.parse(localStorage.getItem(storeKey) ?? '{}')
    return {format: formats.includes(p.format) ? p.format : 'json', zip: p.zip === true}
  } catch {
    return {format: 'json', zip: false}
  }
}

function savePrefs() {
  try {
    localStorage.setItem(storeKey, JSON.stringify({format: format.value, zip: zip.value}))
  } catch { /* хранилище недоступно */
  }
}

const prefs = loadPrefs()
const format = ref(prefs.format)
const zip = ref(prefs.zip)
const from = ref(0)
const to = ref(0)
const path = ref('')
const periods = ref<Period[]>([])
const periodId = ref('')
const docs = ref('')
const error = ref('')
const busy = ref(false)
// Путь введён или выбран пользователем: имя по умолчанию больше не пересчитывается.
let pathTouched = false

const ext = computed(() => zip.value ? 'zip' : format.value)
const canRun = computed(() => from.value > 0 && to.value > 0 && path.value.trim() !== '')

// ymd — дата в виде YYYYMMDD.
function ymd(d: Date): number {
  return d.getFullYear() * 10000 + (d.getMonth() + 1) * 100 + d.getDate()
}

function defaultName(): string {
  return `ledger-${from.value || ''}-${to.value || ''}.${ext.value}`
}

// withExt заменяет расширение пути (известное экспорту) на e или добавляет его.
function withExt(p: string, e: string): string {
  return p.replace(/\.(json|csv|ods|zip)$/i, '') + '.' + e
}

function defaultPath(): string {
  const sep = docs.value.includes('\\') ? '\\' : '/'
  return docs.value ? docs.value.replace(/[\\/]$/, '') + sep + defaultName() : defaultName()
}

watch([from, to], () => {
  if (!pathTouched) path.value = defaultPath()
})

watch([format, zip], () => {
  savePrefs()
  if (path.value) path.value = withExt(path.value, ext.value)
})

function pickPeriod() {
  const p = periods.value.find(x => x.id === periodId.value)
  if (!p) return
  from.value = p.date_from
  to.value = p.date_to
}

// Диапазон по умолчанию: последний период с операциями, иначе текущий месяц.
async function initRange() {
  try {
    periods.value = (await periodApi.list()).items
    const sorted = [...periods.value].sort((a, b) => b.date_from - a.date_from)
    for (const p of sorted) {
      const r = await transactionApi.list({date_from: p.date_from, date_to: p.date_to, account_id: '0', counterparty_id: '0', operation_type: '', kind: '', include_postings: false, page: {limit: 1, offset: 0}})
      if (Number(r.total) > 0) {
        periodId.value = p.id
        pickPeriod()
        return
      }
    }
  } catch (e) {
    error.value = errorText(e)
  }
  const now = new Date()
  from.value = ymd(new Date(now.getFullYear(), now.getMonth(), 1))
  to.value = ymd(new Date(now.getFullYear(), now.getMonth() + 1, 0))
}

onMounted(async () => {
  try {
    docs.value = await DocumentsDir()
  } catch { /* каталог документов неизвестен */
  }
  try {
    // Каталог последнего экспорта вместо документов.
    const last = await LastExportPath()
    const i = Math.max(last.lastIndexOf('/'), last.lastIndexOf('\\'))
    if (i > 0) docs.value = last.slice(0, i)
  } catch { /* путь не сохранён */
  }
  await initRange()
  if (!pathTouched) path.value = defaultPath()
})

async function browse() {
  const chosen = await ChooseExportPath(defaultName(), ext.value)
  if (chosen) {
    pathTouched = true
    path.value = withExt(chosen, ext.value)
  }
}

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const r = await exportApi.export({date_from: from.value, date_to: to.value, format: format.value, path: path.value.trim(), zip: zip.value})
    try {
      await SaveLastExportPath(r.path || path.value.trim())
    } catch { /* состояние не сохранено */
    }
    emit('done', t('export.dialog.done', {count: r.transactions, path: r.path}))
    emit('close')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="export" icon="info" :title="t('export.dialog.title')" :ok-label="t('export.dialog.run')" :busy="busy" :error="error"
              :ok-disabled="!canRun" @ok="submit" @cancel="emit('close')">
    <label>{{ t('export.dialog.format') }}</label>
    <div class="row">
      <label v-for="f in formats" :key="f" class="opt">
        <input v-model="format" type="radio" name="export-format" :value="f" :disabled="busy"/>
        <span>{{ t('export.dialog.format.' + f) }}</span>
      </label>
    </div>
    <label for="ex-period">{{ t('export.dialog.period') }}</label>
    <select id="ex-period" v-model="periodId" :disabled="busy || !periods.length" @change="pickPeriod">
      <option value=""></option>
      <option v-for="p in periods" :key="p.id" :value="p.id">{{ formatDate(p.date_from) }} – {{ formatDate(p.date_to) }}</option>
    </select>
    <label for="ex-from">{{ t('export.dialog.from') }}</label>
    <DateField id="ex-from" v-model="from"/>
    <label for="ex-to">{{ t('export.dialog.to') }}</label>
    <DateField id="ex-to" v-model="to"/>
    <label for="ex-path">{{ t('export.dialog.file') }}</label>
    <div class="row path">
      <input id="ex-path" v-model="path" autocomplete="off" :disabled="busy" @input="pathTouched = true"/>
      <button type="button" :disabled="busy" @click="browse">{{ t('export.dialog.browse') }}</button>
    </div>
    <span></span>
    <FlagField v-model="zip" :label="t('export.dialog.zip')" :disabled="busy"/>
  </BaseDialog>
</template>

<style scoped>
.row {
  display: flex;
  gap: 1rem;
  align-items: center;
}

.opt {
  display: inline-flex;
  gap: 0.35rem;
  align-items: center;
  cursor: pointer;
}

.path input {
  flex: 1;
  min-width: 18rem;
}
</style>
