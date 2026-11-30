<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Analytic} from '@/api/gen/analytic'
import FormField from '@/components/FormField.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useAnalyticForm} from './analyticForm'

// Редактор аналитики: создание (analytic не задана) или изменение кода, названия и признака проверки иерархии
const props = defineProps<{ analytic?: Analytic }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useAnalyticForm(props.analytic)
const {code, name, checkHierarchy, busy, errors, generalError, tr} = form
const formId = useId()

const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="analytic ? tr('dialog.analytic_edit.title_edit') : tr('dialog.analytic_edit.title_new')" resizable bounds-key="analytic_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="analytic-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('analytics.field.code')" :error="errors.code">
        <input :id="f.id" v-model="code" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('analytics.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('analytics.field.check_hierarchy')" :tooltip="tr('analytics.hint.check_hierarchy')">
        <input :id="f.id" v-model="checkHierarchy" type="checkbox" data-test="check-hierarchy">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ tr('dialog.save') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.analytic-form { min-width: 420px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
