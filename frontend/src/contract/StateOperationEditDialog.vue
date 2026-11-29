<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {type StateOperationId, useStateOperationForm} from './stateOperationForm'

// Редактор открытия/закрытия договора: создание (batch не задана), изменение непроведенной операции или просмотр проведенной; поля - дата-время и примечание
const props = withDefaults(defineProps<{ contract: Contract; operation: StateOperationId; batch?: ContractBatch }>(), {batch: undefined})
// saved - id операции после сохранения/проведения/отмены (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useStateOperationForm(props.contract, props.operation, props.batch)
const {viewOnly, busy, tr, errors, generalError} = form
const formId = useId()

const titleKey = computed(() => (viewOnly.value ? 'dialog.state_operation.title_view' : form.current.value ? 'dialog.state_operation.title_edit' : 'dialog.state_operation.title_new'))
const title = computed(() => tr(titleKey.value, {operation: form.operationLabel.value}))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.payout_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('contract.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))
// Нечитаемый текст даты: подсказка о формате (блокирует сохранение); иначе нарушение backend
const dateError = computed(() => (form.dateTime.invalid.value ? form.dateTime.hint.value : errors.value.date_time))

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await form.submit()
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и провести": при успехе диалог закрывается; при нарушениях проведения остается открытым в режиме изменения сохраненной операции
async function onSubmitAndPost(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const r = await form.submitAndPost()
  if (r.id) emit('saved', r.id)
  if (r.posted) emit('close')
}

async function onUnpost(): Promise<void> {
  if (!viewOnly.value || busy.value) return
  if (await form.unpost()) {
    const id = form.current.value?.id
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
  <BaseDialog :title="title" resizable bounds-key="state_operation_edit" submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter default-width="min(520px, 90vw)"
              @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form :id="formId" class="state-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('contract.state_operation.view_notice') }}</p>
      <FormField v-slot="f" :label="tr('contract.state_operation.field.date_time')" :error="dateError">
        <DateTimeField v-model="form.dateTime.text.value" :id="f.id" :readonly="viewOnly" :invalid="f.invalid" :described-by="f.describedBy"
                       :aria-label="tr('contract.state_operation.field.date_time')" data-test="date-time"/>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.state_operation.field.note')">
        <input :id="f.id" v-model="form.note.value" type="text" autocomplete="off" :readonly="viewOnly" data-test="note">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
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
.state-form { min-width: 420px; }
.notice { margin: 0; color: var(--text-disabled); }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
