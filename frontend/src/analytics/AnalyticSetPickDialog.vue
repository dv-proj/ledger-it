<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, ref, useId} from 'vue'
import {analyticService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {violationText} from '@/catalog/violationText'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import AnalyticSetsDialog from './AnalyticSetsDialog.vue'
import AnalyticValuePickers from './AnalyticValuePickers.vue'
import {useAnalyticData} from './analyticData'
import {buildConditions} from './options'
import {listAllAnalyticSets} from './setOptions'

// Выбор комбинации аналитик (кнопка "..." у поля набора): строка на аналитику (в порядке приоритета) - название и поле
// выбора значения по общему правилу (фильтр, список, "..."). "Выбрать" находит набор с таким составом или создает его
// (backend) и возвращает его id. setId - текущий набор поля: его значения подставляются в поля.
// "Список" открывает окно комбинаций в режиме выбора; выбранный там набор возвращается сразу
const props = defineProps<{ setId?: string }>()
const emit = defineEmits<{ close: []; pick: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const formId = useId()
const data = useAnalyticData(true)
const {analytics} = data
const chosen = ref<Record<string, string>>({})
const busy = ref(false)
const error = ref('')
const listing = ref(false)
const pickHint = computed(() => hotkeyHint(t, 'dialog.hint.select', 'Ctrl+Enter'))

onMounted(async () => {
  const id = props.setId ?? ''
  const [, sets] = await Promise.all([data.reload(), id === '' || id === '0' ? Promise.resolve([]) : listAllAnalyticSets().catch(() => [])])
  const set = sets.find((s) => s.id === id)
  // значения подставляются, только если пользователь еще ничего не выбрал
  if (set && Object.keys(chosen.value).length === 0) chosen.value = Object.fromEntries(set.items.map((i) => [i.analytic_id, i.value?.id ?? '']))
})

async function onSubmit(): Promise<void> {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const resp = await analyticService.addAnalyticSet({items: buildConditions(analytics.value, chosen.value)})
    if (resp.violations.length > 0) {
      error.value = resp.violations.map(violationText).join(' ')
      return
    }
    // новый набор появляется в полях выбора наборов
    if (resp.created) bumpRevision('analyticSets')
    emit('pick', resp.set?.id ?? '')
  } catch (err) {
    dialogs.showError(err)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog :title="t('dialog.analytic_set_pick.title')" resizable bounds-key="analytic_set_pick" submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="analytic-set-form" novalidate @submit.prevent="onSubmit">
      <AnalyticValuePickers v-model="chosen" :analytics="analytics" :values-of="data.valuesOf" :empty-label="t('analytic_sets.value.none')" :reload="data.reload"/>
      <p v-if="data.loaded.value && analytics.length === 0" class="hint">{{ t('analytic_sets.no_analytics') }}</p>
      <p v-if="error" class="general-error" role="alert">{{ error }}</p>
    </form>
    <template #footer>
      <button type="button" class="btn" data-test="list" @click="listing = true">{{ t('analytic_sets.button.list') }}</button>
      <button type="submit" class="btn" data-test="pick" :form="formId" :disabled="busy || analytics.length === 0" :title="pickHint">{{ t('dialog.select') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
  <AnalyticSetsDialog v-if="listing" pick-mode @pick="emit('pick', $event)" @close="listing = false"/>
</template>

<style scoped>
.analytic-set-form { min-width: 460px; }
.hint { margin: 6px 0 0; color: var(--text-disabled); }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
