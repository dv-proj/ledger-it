<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import type {OperationCore} from './operationForm'

// Общий каркас диалога операции договора: заголовок, форма с полями (слот), сообщение о проведенной операции, общие ошибки и кнопки
// «Сохранить» (Ctrl+Enter), «Сохранить и провести» (Ctrl+Shift+Enter), «Отменить проведение» (Shift+F9) у проведенной
const props = withDefaults(defineProps<{ form: OperationCore; title: string; boundsKey: string; defaultWidth?: string }>(), {defaultWidth: 'min(560px, 90vw)'})
// saved - id операции после сохранения/проведения/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const formId = useId()
const tr = props.form.tr
const viewOnly = props.form.viewOnly
const busy = props.form.busy
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.payout_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('contract.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await props.form.submit()
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и провести": при успехе диалог закрывается; при нарушениях проведения остается открытым в режиме изменения сохраненной операции
async function onSubmitAndPost(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const r = await props.form.submitAndPost()
  if (r.id) emit('saved', r.id)
  if (r.posted) emit('close')
}

async function onUnpost(): Promise<void> {
  if (!viewOnly.value || busy.value) return
  if (await props.form.unpost()) {
    const id = props.form.current.value?.id
    if (id) emit('saved', id)
  }
}

// Shift+F9 - отменить проведение; Ctrl+Enter и Ctrl+Shift+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F9' && e.shiftKey) {
    e.preventDefault()
    void onUnpost()
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable :bounds-key="boundsKey" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter :default-width="defaultWidth"
              @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form :id="formId" class="operation-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('contract.state_operation.view_notice') }}</p>
      <slot/>
      <p v-if="form.generalError.value" class="general-error" role="alert" data-test="general-errors">{{ form.generalError.value }}</p>
    </form>
    <template #footer>
      <template v-if="viewOnly">
        <button type="button" class="btn" data-test="unpost" :disabled="busy" :title="unpostHint" @click="onUnpost">{{ unpostLabel }}</button>
      </template>
      <template v-else>
        <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
        <button type="button" class="btn" data-test="save-and-post" :disabled="busy" :title="postHint" @click="onSubmitAndPost">{{ postLabel }}</button>
      </template>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ viewOnly ? tr('dialog.close') : tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.operation-form { min-width: 460px; }
.notice { margin: 0; color: var(--text-disabled); }
.general-error { margin: 6px 0; color: var(--danger); }
/* Поле суммы со знаком валюты; общие для диалогов операций */
.operation-form :deep(.with-mark) { display: flex; align-items: center; gap: 6px; }
.operation-form :deep(.with-mark > :first-child) { flex: 1; min-width: 0; }
.operation-form :deep(.mark) { min-width: 1.2em; color: var(--text-disabled); white-space: nowrap; }
.operation-form :deep(.hint-text) { color: var(--text-disabled); }
</style>
