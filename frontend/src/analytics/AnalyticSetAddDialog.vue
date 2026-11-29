<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {Analytic, AnalyticValue} from '@/api/gen/analytic'
import {analyticService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {violationText} from '@/catalog/violationText'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import AnalyticValuePickers from './AnalyticValuePickers.vue'
import {buildConditions} from './options'

// Добавление комбинации (временная функция для пробы): по значению на аналитику; backend находит набор с таким составом
// или создает его. Результат (id и создан/найден) показывается в окне, окно остается открытым для следующей комбинации
const props = defineProps<{
  analytics: readonly Analytic[]
  valuesOf: (analyticId: string) => readonly AnalyticValue[]
  reload: () => Promise<void> | void
}>()
const emit = defineEmits<{ close: []; added: [id: string] }>()

const {t} = useI18n()
const dialogs = useDialogs()
const formId = useId()
const chosen = ref<Record<string, string>>({})
const busy = ref(false)
const result = ref('')
const error = ref('')
const saveHint = computed(() => hotkeyHint(t, 'analytic_sets.hint.add', 'Ctrl+Enter'))

async function onSubmit(): Promise<void> {
  if (busy.value) return
  busy.value = true
  result.value = ''
  error.value = ''
  try {
    const resp = await analyticService.addAnalyticSet({items: buildConditions(props.analytics, chosen.value)})
    if (resp.violations.length > 0) {
      error.value = resp.violations.map(violationText).join(' ')
      return
    }
    const id = resp.set?.id ?? ''
    // новый набор появляется в полях выбора наборов
    if (resp.created) bumpRevision('analyticSets')
    result.value = t(resp.created ? 'analytic_sets.add.created' : 'analytic_sets.add.found', {id})
    emit('added', id)
  } catch (err) {
    dialogs.showError(err)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog :title="t('dialog.analytic_set_add.title')" resizable bounds-key="analytic_set_add" submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="analytic-set-form" novalidate @submit.prevent="onSubmit">
      <AnalyticValuePickers v-model="chosen" :analytics="analytics" :values-of="valuesOf" :empty-label="t('analytic_sets.value.none')" :reload="reload"/>
      <p v-if="result" class="result" role="status" data-test="result">{{ result }}</p>
      <p v-if="error" class="general-error" role="alert">{{ error }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ t('analytic_sets.button.add') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.analytic-set-form { min-width: 460px; }
.result { margin: 8px 0 0; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
