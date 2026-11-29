<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {nextTick, onMounted, ref, shallowRef, watch} from 'vue'
import type {AnalyticSet} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import CatalogFrame from '@/catalog/CatalogFrame.vue'
import {reloadOnRevision} from '@/catalog/revisions'
import {usePick} from '@/catalog/usePick'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import AnalyticSetAddDialog from './AnalyticSetAddDialog.vue'
import AnalyticValuePickers from './AnalyticValuePickers.vue'
import {useAnalyticData} from './analyticData'
import {buildConditions, setCell} from './options'

// Окно комбинаций аналитик: фильтр (по значению на аналитику, пусто - не фильтровать) и таблица наборов:
// id и по столбцу на аналитику в порядке приоритета. Позже здесь появится отбор проводок ГК.
// pickMode - окно открыто для выбора набора (см. catalog/usePick.ts): Enter и двойной щелчок выбирают строку
const props = defineProps<{ pickMode?: boolean; asTab?: boolean }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const shell = useShell()
const data = useAnalyticData(true)
const {analytics} = data

const filter = ref<Record<string, string>>({})
const sets = shallowRef<AnalyticSet[]>([])
const selectedId = ref('')
const loading = ref(false)
const loaded = ref(false)
const adding = ref(false)
let seq = 0

const tableEl = ref<HTMLElement | null>(null)
const focusTable = (): void => void nextTick(() => tableEl.value?.focus())

// Применяет фильтр: наборы, удовлетворяющие всем непустым условиям; preferId - выбрать этот набор
const apply = reloadOnRevision(['analytics', 'analyticValues', 'analyticSets'], async (preferId?: string): Promise<void> => {
  const my = ++seq
  loading.value = true
  try {
    const resp = await analyticService.listAnalyticSets({conditions: buildConditions(analytics.value, filter.value)})
    if (my !== seq) return
    sets.value = resp.sets
    loaded.value = true
    const want = preferId ?? selectedId.value
    selectedId.value = resp.sets.some((s) => s.id === want) ? want : (resp.sets[0]?.id ?? '')
  } catch (err) {
    if (my === seq) dialogs.showError(err)
  } finally {
    if (my === seq) loading.value = false
  }
})

onMounted(async () => {
  await data.reload()
  await apply()
})
watch(adding, (v) => {
  if (!v) focusTable()
})

function clearFilter(): void {
  filter.value = {}
  void apply()
}

function move(step: number): void {
  const list = sets.value
  if (list.length === 0) return
  const index = list.findIndex((s) => s.id === selectedId.value)
  const next = index < 0 ? 0 : Math.min(Math.max(index + step, 0), list.length - 1)
  selectedId.value = list[next]!.id
}

// Горячие клавиши окна: F5 - применить фильтр, F2 - добавить комбинацию; Esc обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (adding.value || dialogs.confirm.value || dialogs.message.value) return
  if (e.key === 'F5') {
    e.preventDefault()
    void apply()
  } else if (e.key === 'F2') {
    e.preventDefault()
    adding.value = true
  }
}

// Редактора наборов нет: вне режима выбора Enter и двойной щелчок ничего не делают
const {picking, chooseSelected, activate} = usePick(() => props.pickMode, () => selectedId.value, (id) => emit('pick', id), () => undefined)

function onTableKeydown(e: KeyboardEvent): void {
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    move(e.key === 'ArrowDown' ? 1 : -1)
  } else if (e.key === 'Enter') {
    e.preventDefault()
    activate()
  }
}

const onAdded = (id: string): Promise<void> => apply(id)
</script>

<template>
  <CatalogFrame :title="t('dialog.analytic_sets.title')" bounds-key="analytic_sets" reference="analyticSets" :pick-mode="pickMode" :as-tab="asTab" initial-focus=".table-wrap"
                default-width="min(860px, 80vw)" default-height="min(560px, 80vh)" @close="emit('close')" @keydown="onKeydown">
    <div class="analytic-sets">
      <fieldset class="filter">
        <legend>{{ t('analytic_sets.filter') }}</legend>
        <AnalyticValuePickers v-model="filter" :analytics="analytics" :values-of="data.valuesOf" :empty-label="t('analytic_sets.value.any')" :reload="data.reload"/>
        <p v-if="data.loaded.value && analytics.length === 0" class="hint">{{ t('analytic_sets.no_analytics') }}</p>
        <div class="filter-buttons">
          <button type="button" class="btn" data-test="apply" :title="hotkeyHint(t, 'analytic_sets.hint.apply', 'F5')" :disabled="loading" @click="apply()">{{ t('analytic_sets.button.apply') }}</button>
          <button type="button" class="btn" data-test="clear" @click="clearFilter">{{ t('analytic_sets.button.clear') }}</button>
        </div>
      </fieldset>
      <div ref="tableEl" class="table-wrap" tabindex="0" @keydown="onTableKeydown">
        <table>
          <thead>
          <tr>
            <th class="id">{{ t('analytic_sets.column.id') }}</th>
            <th v-for="a in analytics" :key="a.id" :title="a.name">{{ a.name || a.code }}</th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="s in sets" :key="s.id" :class="{selected: s.id === selectedId}" :aria-selected="s.id === selectedId" @click="selectedId = s.id"
              @dblclick="selectedId = s.id; activate()">
            <td class="id">{{ s.id }}</td>
            <td v-for="a in analytics" :key="a.id">{{ setCell(s, a.id, shell.codeSeparator.value) }}</td>
          </tr>
          <tr v-if="sets.length === 0 && loaded" class="empty">
            <td :colspan="analytics.length + 1">{{ t('analytic_sets.empty') }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn" data-test="add" :title="hotkeyHint(t, 'analytic_sets.hint.add_open', 'F2')" :disabled="analytics.length === 0" @click="adding = true">{{ t('analytic_sets.button.add') }}</button>
      <button v-if="picking" type="button" class="btn" data-test="pick" :title="hotkeyHint(t, 'dialog.hint.select', 'Enter')" :disabled="!selectedId" @click="chooseSelected">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t(picking ? 'dialog.cancel' : 'dialog.close') }}</button>
    </template>
  </CatalogFrame>
  <AnalyticSetAddDialog v-if="adding" :analytics="analytics" :values-of="data.valuesOf" :reload="data.reload" @close="adding = false" @added="onAdded"/>
</template>

<style scoped>
.analytic-sets { flex: 1; min-height: 240px; display: flex; flex-direction: column; gap: 8px; }
.filter { margin: 0; padding: 6px 10px 8px; border: 1px solid var(--border); border-radius: 4px; display: flex; flex-direction: column; gap: 6px; }
.filter-buttons { display: flex; gap: 8px; }
.hint { margin: 0; color: var(--text-disabled); }
table { border-collapse: collapse; width: 100%; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 280px; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.id { text-align: right; width: 1%; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.selected { background: var(--hover); }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
