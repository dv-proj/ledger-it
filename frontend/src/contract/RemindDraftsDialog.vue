<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Contract, ContractBatch} from '@/api/gen/contract'
import DateInput from '@/components/DateInput.vue'
import FormField from '@/components/FormField.vue'
import TimeInput from '@/components/TimeInput.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useShell} from '@/shell/store'
import {REMIND_DRAFTS_MAX, useRemindDraftsForm} from './remindDraftsForm'

// Диалог «Создать черновики»: черновики операции договора по ее правилам напоминаний на период или на N повторений;
// образец (sample) - выбранная операция. После создания показывается итог: сколько создано и какие даты пропущены
const props = defineProps<{ contract: Contract; sample: ContractBatch }>()
// created - черновики созданы (список операций нужно перечитать)
const emit = defineEmits<{ close: []; created: [ids: string[]] }>()

const shell = useShell()
const form = useRemindDraftsForm(props.contract, props.sample)
const {tr, mode, busy, errors, generalError, summary} = form
const formId = useId()

const title = computed(() => tr('dialog.remind_drafts.title', {operation: form.operationLabel.value}))
const createLabel = computed(() => tr('dialog.remind_drafts.create'))
const createHint = computed(() => hotkeyHint(tr, 'dialog.hint.remind_create', 'Ctrl+Enter'))
const sampleText = computed(() => tr('contract.remind_drafts.sample_text', {id: props.sample.id, date: shell.formatDateTime(props.sample.date_time)}))

async function onSubmit(): Promise<void> {
  if (busy.value || summary.value) return
  const ids = await form.submit()
  if (ids) emit('created', ids)
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="remind_drafts" submit-on-ctrl-enter default-width="min(560px, 90vw)" @close="emit('close')" @submit="onSubmit">
    <div v-if="summary" class="summary" data-test="summary">
      <p data-test="created">{{ tr('contract.remind_drafts.created', {count: summary.createdIds.length}) }}</p>
      <template v-if="summary.skipped.length > 0">
        <p>{{ tr('contract.remind_drafts.skipped') }}</p>
        <ul class="skipped">
          <li v-for="(s, i) in summary.skipped" :key="i" data-test="skipped">{{ s.date }} — {{ s.reason }}</li>
        </ul>
      </template>
    </div>
    <form v-else :id="formId" class="drafts-form" novalidate @submit.prevent="onSubmit">
      <FormField :label="tr('contract.remind_drafts.field.sample')">
        <span data-test="sample">{{ sampleText }}</span>
      </FormField>
      <FormField :label="tr('contract.remind_drafts.field.rules')">
        <span data-test="rules">{{ form.rules.value.join('; ') }}</span>
      </FormField>
      <FormField :label="tr('contract.remind_drafts.field.mode')">
        <div class="modes" role="radiogroup">
          <label><input v-model="mode" type="radio" value="period" data-test="mode-period"> {{ tr('contract.remind_drafts.mode.period') }}</label>
          <label><input v-model="mode" type="radio" value="count" data-test="mode-count"> {{ tr('contract.remind_drafts.mode.count') }}</label>
        </div>
      </FormField>
      <FormField v-slot="f" :label="tr('contract.remind_drafts.field.date_from')" :error="errors.date_from">
        <DateInput :id="f.id" v-model="form.dateFrom.value" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-from"/>
      </FormField>
      <FormField v-if="mode === 'period'" v-slot="f" :label="tr('contract.remind_drafts.field.date_to')" :error="errors.date_to">
        <DateInput :id="f.id" v-model="form.dateTo.value" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-to"/>
      </FormField>
      <FormField v-else v-slot="f" :label="tr('contract.remind_drafts.field.count')" :error="errors.count">
        <input :id="f.id" :value="form.count.value" type="number" min="1" :max="REMIND_DRAFTS_MAX" step="1" class="count" :aria-invalid="f.invalid || undefined"
               :aria-describedby="f.describedBy" data-test="count" @input="form.count.value = ($event.target as HTMLInputElement).value">
      </FormField>
      <FormField v-slot="f" :label="tr('contract.remind_drafts.field.time')" :error="errors.time_of_day" :hint="tr('contract.remind_drafts.hint')">
        <TimeInput :id="f.id" v-model="form.time.value" :invalid="f.invalid" :described-by="f.describedBy" data-test="time"/>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
    </form>
    <template #footer>
      <button v-if="!summary" type="submit" class="btn" :form="formId" :disabled="busy" :title="createHint" data-test="create">{{ createLabel }}</button>
      <button type="button" class="btn" data-test="close" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ summary ? tr('dialog.close') : tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.drafts-form, .summary { min-width: 440px; }
.modes { display: flex; gap: 16px; padding-top: 3px; }
.count { width: 8em; }
.skipped { margin: 4px 0; padding-left: 18px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
