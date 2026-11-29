<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import {useBrowse} from '@/catalog/browse'
import DateInput from '@/components/DateInput.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import type {useContractForm} from './contractForm'
import ContractRemindRules from './ContractRemindRules.vue'

// Общий каркас диалогов договора всех видов: заголовок с видом договора, вкладки («Основные данные», вкладки вида, «Напоминания»),
// общие поля, сообщения и кнопки. Диалог вида создает форму (useContractForm с своим видом) и заполняет слоты:
// main - параметры вида на основной вкладке, tab-<id> - содержимое вкладок вида (tabs), remind-hint - подсказка над напоминаниями
const props = withDefaults(defineProps<{
  form: ReturnType<typeof useContractForm>
  // Вкладки вида между основной и «Напоминаниями»
  tabs?: { id: string; label: string }[]
  boundsKey: string
  defaultWidth?: string
}>(), {tabs: () => [], defaultWidth: 'min(720px, 90vw)'})
// saved - id договора после сохранения (по нему список выбирает строку)
// amend - открыть «Изменение условий» по этому договору (диалог договора при этом закрывается)
const emit = defineEmits<{ close: []; saved: [id: string]; amend: [] }>()

const form = props.form
const {analyticSet, currency, dateStart, dateEnd, note, locked, termsLocked, busy, errors, generalError, tr} = form
const formId = useId()
const browse = useBrowse()

const MAIN_TAB = 'main'
const REMIND_TAB = 'remind'
const tab = ref(MAIN_TAB)
const allTabs = computed(() => [{id: MAIN_TAB, label: tr('contract.tab.main')}, ...props.tabs, {id: REMIND_TAB, label: tr('contract.remind.title')}])

const title = computed(() => tr(form.current.value ? 'dialog.contract_edit.title_edit' : 'dialog.contract_edit.title_new', {kind: form.kindLabel.value}))
const noneLabel = computed(() => tr('picker.not_set'))
const lockedHint = computed(() => (locked.value && !termsLocked.value ? tr('contract.hint.locked') : undefined))

const browseAnalyticSet = (): Promise<void> => browse('analyticSets', form.loadAnalyticSets, (id) => (analyticSet.value = id), analyticSet.value)
const browseCurrency = (): Promise<void> => browse('currencies', form.loadCurrencies, (id) => (currency.value = id))

form.loadAll()

async function onSubmit(): Promise<void> {
  if (busy.value) return
  const r = await form.submit()
  if (r.contract) emit('saved', r.contract.id)
  if (r.done) emit('close')
}
</script>

<template>
  <BaseDialog :title="title" resizable :bounds-key="boundsKey" submit-on-ctrl-enter :default-width="defaultWidth" @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="contract-form" novalidate @submit.prevent="onSubmit">
      <div v-if="termsLocked" class="terms-locked" data-test="terms-locked">
        <span>{{ tr('contract.hint.terms_locked') }}</span>
        <button v-if="form.canAmend.value" type="button" class="btn" data-test="amend" :title="tr('contract.button.amend_hint')" @click="emit('amend')">{{ tr('contract.button.amend') }}</button>
      </div>
      <div class="tab-bar" role="tablist" data-test="contract-tabs">
        <button v-for="t in allTabs" :key="t.id" type="button" role="tab" class="tab" :class="{active: tab === t.id}" :aria-selected="tab === t.id"
                :data-test="`tab-${t.id}`" @click="tab = t.id">{{ t.label }}</button>
      </div>

      <div v-show="tab === MAIN_TAB" class="tab-page" data-test="tab-page-main">
        <FormField v-slot="f" :label="tr('contract.field.analytic_set')" :error="errors.analyticSet">
          <PickerSelect :id="f.id" v-model="analyticSet" state-key="analyticSet" :options="form.analyticSetChoices.value" :empty-label="noneLabel" browsable :disabled="termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="analyticSet" @browse="browseAnalyticSet"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.field.currency')" :error="errors.currency" :hint="lockedHint">
          <PickerSelect :id="f.id" v-model="currency" state-key="currency" :options="form.currencyChoices.value" :empty-label="noneLabel" browsable :disabled="locked || termsLocked"
                        :invalid="f.invalid" :described-by="f.describedBy" data-test="currency" @browse="browseCurrency"/>
        </FormField>
        <FormField :label="tr('contract.field.state')">
          <span data-test="state">{{ form.stateLabel.value }}</span>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.field.date_start')" :error="errors.date_start">
          <DateInput :id="f.id" v-model="dateStart" clearable :disabled="termsLocked" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-start"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.field.date_end')" :error="errors.date_end">
          <DateInput :id="f.id" v-model="dateEnd" clearable :disabled="termsLocked" :invalid="f.invalid" :described-by="f.describedBy" data-test="date-end"/>
        </FormField>
        <FormField v-slot="f" :label="tr('contract.field.note')">
          <input :id="f.id" v-model="note" type="text" autocomplete="off" data-test="note">
        </FormField>
        <slot name="main"/>
      </div>

      <div v-for="t in tabs" v-show="tab === t.id" :key="t.id" class="tab-page" :data-test="`tab-page-${t.id}`">
        <slot :name="`tab-${t.id}`"/>
      </div>

      <div v-show="tab === REMIND_TAB" class="tab-page" data-test="tab-page-remind">
        <ContractRemindRules :form="form">
          <template #hint><slot name="remind-hint"/></template>
        </ContractRemindRules>
      </div>
      <p v-if="generalError" class="general-error" role="alert" data-test="general-errors">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter')">{{ tr('dialog.save') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.contract-form { min-width: 520px; }
.general-error { margin: 6px 0; color: var(--danger); }
.terms-locked { display: flex; align-items: center; gap: 12px; margin: 0 0 8px; color: var(--text-disabled); }
.terms-locked .btn { flex: none; }
.tab-bar { display: flex; gap: 2px; margin: 0 0 8px; border-bottom: 1px solid var(--border); }
.tab { padding: 4px 12px; border: 1px solid transparent; border-bottom: none; background: transparent; color: inherit; cursor: pointer; }
.tab.active { border-color: var(--border); background: var(--content-bg); font-weight: 600; margin-bottom: -1px; }
</style>
