<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useSalaryAccountForm} from './salaryAccountForm'

// Редактор вида начисления/удержания: создание (salaryAccount не задан) или изменение
const props = defineProps<{ salaryAccount?: SalaryAccount }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useSalaryAccountForm(props.salaryAccount)
const {name, account, direction, analyticSet, accountChoices, analyticSetChoices, busy, errors, generalError, tr} = form
const formId = useId()
const browse = useBrowse()

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const noneLabel = computed(() => tr('picker.not_set'))
const browseAccount = (): Promise<void> => browse('accounts', form.loadAccounts, (id) => (account.value = id))

const browseAnalyticSet = (): Promise<void> => browse('analyticSets', form.loadAnalyticSets, (id) => (analyticSet.value = id), analyticSet.value)

onMounted(() => void Promise.all([form.loadAccounts(), form.loadAnalyticSets()]))

async function onSubmit(): Promise<void> {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved.id)
}
</script>

<template>
  <BaseDialog :title="salaryAccount ? tr('dialog.salary_account_edit.title_edit') : tr('dialog.salary_account_edit.title_new')" resizable bounds-key="salary_account_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="salary-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('salary.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" data-test="name" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('salary.field.account')" :error="errors.account" :hint="tr('salary.hint.account')">
        <PickerSelect :id="f.id" v-model="account" state-key="account" :options="accountChoices" :empty-label="noneLabel" browsable :invalid="f.invalid"
                      :described-by="f.describedBy" data-test="account" @browse="browseAccount"/>
      </FormField>
      <FormField v-slot="f" :label="tr('salary.field.analytic_set')" :error="errors.analyticSet" :hint="tr('salary.hint.analytic_set')">
        <PickerSelect :id="f.id" v-model="analyticSet" state-key="analyticSet" :options="analyticSetChoices" :empty-label="noneLabel" browsable :invalid="f.invalid"
                      :described-by="f.describedBy" data-test="analyticSet" @browse="browseAnalyticSet"/>
      </FormField>
      <FormField v-slot="f" :label="tr('salary.field.direction')" :error="errors.direction">
        <select :id="f.id" v-model.number="direction" data-test="direction" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option :value="SalaryDirection.SALARY_DIRECTION_ACCRUAL">{{ tr('salary.direction.accrual') }}</option>
          <option :value="SalaryDirection.SALARY_DIRECTION_DEDUCTION">{{ tr('salary.direction.deduction') }}</option>
        </select>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.salary-form { min-width: 520px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
