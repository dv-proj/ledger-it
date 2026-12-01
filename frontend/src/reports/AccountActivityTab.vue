<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import BatchViewDialog from '@/batches/BatchViewDialog.vue'
import {useBrowse} from '@/catalog/browse'
import DateTimeField from '@/components/DateTimeField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {PostedFilter} from '@/api/gen/batch'
import {useShell} from '@/shell/store'
import {whileTabShown} from '@/tabs/active'
import {saveHtmlReport} from '@/api/shell'
import {activityFileName, activityHtml, BATCH_LINK_MESSAGE, type ActivityDocInput, type ActivityTheme} from './activityHtml'
import {type ActivityFormed, useAccountActivity} from './accountActivity'

// Вкладка отчета «Движение по счету» (только чтение): параметры, проводки за период, итоги по валютам
const {t} = useI18n()
const shell = useShell()
const dialogs = useDialogs()
// instanceId - экземпляр отчета: каждое открытие отчета - своя вкладка со своими параметрами
const props = defineProps<{instanceId: string}>()
const report = useAccountActivity(props.instanceId)
const {params, formed, violations, accountInvalid, dateFromInvalid, dateToInvalid} = report

// Тело отчета показывается после успешного формирования (без нарушений параметров). Шапка, строки и итоги
// сформированы по снимку настроек и не следят за изменениями до нового формирования
const hasReport = computed(() => formed.value !== null && violations.value.length === 0)

const dateHint = computed(() => t('rates.filter.datetime_invalid', {format: `${shell.dateFormat.value} ${shell.timeFormat.value}`}))

// Кнопка "...": окно справочника счетов в режиме выбора
const browse = useBrowse()
const browseAccount = (): Promise<void> => browse('accounts', report.loadAccounts, (id) => (params.accountId = id))

// Документ отчета: на экране - в теме приложения и со ссылками на операции; для файла и печати - светлый, без ссылок
const darkMedia = typeof window.matchMedia === 'function' ? window.matchMedia('(prefers-color-scheme: dark)') : null
const systemDark = ref(darkMedia?.matches ?? false)
const onSystemTheme = (e: MediaQueryListEvent): void => {
  systemDark.value = e.matches
}
const screenTheme = computed<ActivityTheme>(() => (shell.theme.value === 'dark' || (shell.theme.value === 'system' && systemDark.value) ? 'dark' : 'light'))
// Документ - на языке, с которым отчет сформирован; на экране следует только за темой
const docInput = (f: ActivityFormed): ActivityDocInput => ({t: f.fmt.t, account: f.account, period: f.period, settings: f.settings, rows: f.rows, totals: f.totals})
const screenHtml = computed(() => (hasReport.value && formed.value ? activityHtml(docInput(formed.value), {theme: screenTheme.value, links: true}) : ''))
const plainHtml = (f: ActivityFormed): string => activityHtml(docInput(f))

// Щелчок по номеру операции в документе открывает операцию для просмотра. Документ сам ловит щелчок и присылает
// сообщение (см. BATCH_LINK_MESSAGE): у iframe только allow-scripts, без доступа к документу из окна.
const viewBatch = ref<string | null>(null)
const frameEl = ref<HTMLIFrameElement | null>(null)
function onFrameMessage(e: MessageEvent): void {
  if (!frameEl.value || e.source !== frameEl.value.contentWindow) return
  const data = e.data as {type?: unknown; batch?: unknown} | null
  if (data?.type !== BATCH_LINK_MESSAGE || typeof data.batch !== 'string' || data.batch === '') return
  viewBatch.value = data.batch
}

// Печать: светлый документ в скрытом iframe (экранный может быть в темной теме)
function print(): void {
  const f = formed.value
  if (!hasReport.value || !f) return
  const frame = document.createElement('iframe')
  frame.setAttribute('sandbox', 'allow-same-origin allow-modals')
  frame.style.cssText = 'position:fixed;width:0;height:0;border:0;visibility:hidden'
  frame.addEventListener('load', () => {
    try {
      frame.contentWindow?.print()
    } finally {
      setTimeout(() => frame.remove(), 1000)
    }
  })
  frame.srcdoc = plainHtml(f)
  document.body.appendChild(frame)
}

// Сохранение в HTML-файл через нативный диалог; отмена - пустой путь
async function save(): Promise<void> {
  const f = formed.value
  if (!hasReport.value || !f) return
  const name = activityFileName(f.accountCode, f.shown.dateFrom, f.shown.dateTo)
  try {
    await saveHtmlReport(name, plainHtml(f))
  } catch (err) {
    dialogs.showError(err)
  }
}

// F5 работает, пока вкладка показана и поверх нет диалогов (слушатели окна действуют, только пока вкладка показана)
const dialogOpen = (): boolean => viewBatch.value !== null || dialogs.anyOpen()
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void report.run()
}

whileTabShown(() => {
  window.addEventListener('keydown', onWindowKeydown)
  window.addEventListener('message', onFrameMessage)
  // тема системы могла смениться, пока вкладка была скрыта
  systemDark.value = darkMedia?.matches ?? false
  darkMedia?.addEventListener?.('change', onSystemTheme)
}, () => {
  window.removeEventListener('keydown', onWindowKeydown)
  darkMedia?.removeEventListener?.('change', onSystemTheme)
  window.removeEventListener('message', onFrameMessage)
})

// Вкладка сохраняется до закрытия (не пересоздается при переключении): параметры и счета читаются один раз при создании
onMounted(() => report.init())
</script>

<template>
  <div class="activity">
    <div class="filter">
      <label>
        <span>{{ t('activity.filter.date_from') }}</span>
        <DateTimeField v-model="params.dateFrom" :invalid="dateFromInvalid" :title="dateFromInvalid ? dateHint : undefined" data-test="date-from"/>
      </label>
      <label>
        <span>{{ t('activity.filter.date_to') }}</span>
        <DateTimeField v-model="params.dateTo" :invalid="dateToInvalid" :title="dateToInvalid ? dateHint : undefined" data-test="date-to"/>
      </label>
      <label class="account">
        <span>{{ t('activity.filter.account') }}</span>
        <PickerSelect v-model="params.accountId" state-key="account" :options="report.accountChoices.value" :placeholder="t('activity.filter.account_placeholder')" browsable
                      :invalid="accountInvalid" data-test="account-filter" @browse="browseAccount"/>
      </label>
      <label class="check">
        <input v-model="params.excludeSubaccounts" type="checkbox" data-test="exclude-subaccounts">
        <span>{{ t('activity.filter.exclude_subaccounts') }}</span>
      </label>
      <label>
        <span>{{ t('activity.filter.posted') }}</span>
        <select v-model.number="params.posted" data-test="posted-filter">
          <option :value="PostedFilter.POSTED_FILTER_UNSPECIFIED">{{ t('batches.filter.posted_any') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_YES">{{ t('batches.filter.posted_yes') }}</option>
          <option :value="PostedFilter.POSTED_FILTER_NO">{{ t('batches.filter.posted_no') }}</option>
        </select>
      </label>
      <button type="button" class="btn" data-test="run" :disabled="report.loading.value" :title="hotkeyHint(t, 'activity.hint.run', 'F5')" @click="report.run()">{{ t('activity.button.run') }}</button>
      <button type="button" class="btn" data-test="save-html" :disabled="!hasReport" @click="save()">{{ t('activity.button.save_html') }}</button>
      <button type="button" class="btn" data-test="print" :disabled="!hasReport" @click="print()">{{ t('activity.button.print') }}</button>
    </div>
    <p v-if="dateFromInvalid || dateToInvalid" class="filter-error" role="alert">{{ dateHint }}</p>
    <p v-for="(text, i) in violations" :key="i" class="filter-error" role="alert" data-test="violation">{{ text }}</p>

    <iframe v-if="hasReport" ref="frameEl" class="doc" sandbox="allow-scripts" :srcdoc="screenHtml" :title="t('activity.title')" data-test="report"/>

    <BatchViewDialog v-if="viewBatch !== null" :batch-id="viewBatch" @close="viewBatch = null"/>
  </div>
</template>

<style scoped>
.activity { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; }
.filter .account { min-width: 280px; }
.filter .check { flex-direction: row; align-items: center; gap: 4px; padding-bottom: 4px; }
.filter-error { margin: 0; font-size: 12px; color: var(--danger); }
/* Документ отчета занимает оставшуюся высоту и прокручивается целиком */
.doc { flex: 1; min-height: 0; width: 100%; border: 1px solid var(--border); background: var(--content-bg); }
</style>
