<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, ref, useId} from 'vue'
import type {Account} from '@/api/gen/account'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Exchange} from '@/api/gen/exchange'
import {useBrowse} from '@/catalog/browse'
import AmountInput from '@/components/AmountInput.vue'
import DateTimeField from '@/components/DateTimeField.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useFormViolationReport} from '@/docform/violationReport'
import {useShell} from '@/shell/store'
import {useExchangeForm} from './exchangeForm'

// Редактор обмена валюты: создание (exchange не задан), изменение неразнесенного или просмотр разнесенного обмена
// reloadCounterparties - перечитать список counterparties после работы с окном справочника (кнопка "...")
// reloadAccounts - перечитать список счетов после создания счета кнопкой "+"
const props = withDefaults(defineProps<{ exchange?: Exchange; accounts: readonly Account[]; counterparties?: readonly Counterparty[]; reloadCounterparties?: () => Promise<void>; reloadAccounts?: () => Promise<void> }>(),
  {exchange: undefined, counterparties: () => [], reloadCounterparties: undefined, reloadAccounts: undefined})
// saved - id обмена после сохранения/разноски/отмены разноски (по нему список выбирает строку)
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const shell = useShell()
const form = useExchangeForm(props.exchange, () => props.accounts, () => props.counterparties)
const {dateTime, counterparty, note, fromAccount, toAccount, fromAmount, toAmount, fromDigits, toDigits, fromMark, toMark, fromCurrency, toCurrency, viewOnly, busy, errors, generalErrors, tr} = form
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно со всеми нарушениями после неудачного сохранения/разноски/отмены разноски; подписи - как у полей формы
const report = useFormViolationReport(form, {
  tr, root: formEl,
  captions: {
    header: {date_time: 'exchanges.field.date_time', counterparty_id: 'exchanges.field.counterparty', from_account_id: 'exchanges.field.from_account',
      from_amount: 'exchanges.field.from_amount', to_account_id: 'exchanges.field.to_account', to_amount: 'exchanges.field.to_amount'},
  },
})
const title = computed(() => tr(viewOnly.value ? 'dialog.exchange_edit.title_view' : form.current.value ? 'dialog.exchange_edit.title_edit' : 'dialog.exchange_edit.title_new'))
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const postLabel = computed(() => tr('dialog.exchange_edit.save_and_post'))
const postHint = computed(() => hotkeyHint(tr, 'dialog.hint.save_and_post', 'Ctrl+Shift+Enter'))
const unpostLabel = computed(() => tr('exchanges.button.unpost'))
const unpostHint = computed(() => hotkeyHint(tr, 'dialog.hint.unpost', 'Shift+F9'))

// Кнопка "...": окно справочника контрагентов в режиме выбора
const browse = useBrowse()
const browseCounterparty = (): Promise<void> =>
  browse('counterparties', async () => void (await props.reloadCounterparties?.()), (id) => (counterparty.value = form.counterpartyCodeOf(id)))

// Кнопка "..." у поля счета: окно счетов в режиме выбора (там же можно создать или изменить счет); после него список счетов
// перечитывается и выбранный счет подставляется в поле
const browseAccount = (side: 'from' | 'to'): Promise<void> =>
  browse('accounts', async () => void (await props.reloadAccounts?.()), (id) => {
    const code = form.accountCodeOf(id)
    if (code !== '') (side === 'from' ? fromAccount : toAccount).value = code
  })

async function onSubmit(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const saved = await report.run(form.submit, 'save')
  if (saved) {
    emit('saved', saved.id)
    emit('close')
  }
}

// "Сохранить и разнести": при успехе диалог закрывается; при нарушениях разноски остается открытым в режиме изменения сохраненного обмена
async function onSubmitAndPost(): Promise<void> {
  if (busy.value || viewOnly.value) return
  const r = await report.run(form.submitAndPost, (r) => (r.id ? 'post' : 'save'))
  if (r.id) emit('saved', r.id)
  if (r.posted) emit('close')
}

// Отмена разноски: при успехе диалог остается открытым в режиме изменения, список перечитается по saved
async function onUnpost(): Promise<void> {
  if (!viewOnly.value || busy.value) return
  if (await report.run(form.unpost, 'unpost')) {
    const id = form.current.value?.id
    if (id) emit('saved', id)
  }
}

// Shift+F9 - отменить разноску; Ctrl+Enter и Ctrl+Shift+Enter обрабатывает BaseDialog
function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'F9' && e.shiftKey) {
    e.preventDefault()
    void onUnpost()
  }
}
</script>

<template>
  <BaseDialog :title="title" resizable bounds-key="exchange_edit"
              submit-on-ctrl-enter alt-submit-on-ctrl-shift-enter @close="emit('close')" @submit="onSubmit" @alt-submit="onSubmitAndPost" @keydown="onKeydown">
    <form ref="formEl" :id="formId" class="exchange-form" novalidate @submit.prevent="onSubmit">
      <p v-if="viewOnly" class="notice" data-test="view-notice">{{ tr('exchanges.view_notice') }}</p>
      <FormField v-slot="f" :label="tr('exchanges.field.date_time')" :error="errors.dateTime">
        <DateTimeField v-model="dateTime" :id="f.id" :disabled="viewOnly" :invalid="f.invalid || !form.dateTimeValid.value" :described-by="f.describedBy"
                       :title="form.dateTimeValid.value ? undefined : form.dateTimeHint.value" :aria-label="tr('exchanges.field.date_time')"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.counterparty')" :error="errors.counterparty">
        <PickerSelect :id="f.id" v-model="counterparty" state-key="counterparty" :options="form.counterpartyChoices.value" :empty-label="tr('picker.not_set')" browsable :disabled="viewOnly"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="counterparty" @browse="browseCounterparty"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.from_account')" :error="errors.fromAccount">
        <PickerSelect :id="f.id" v-model="fromAccount" state-key="account" :options="form.accountChoices.value" :empty-label="tr('picker.not_set')" browsable :disabled="viewOnly"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="from-account" @browse="browseAccount('from')"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.from_amount')" :error="errors.fromAmount">
        <span class="amount-row">
          <AmountInput :id="f.id" v-model="fromAmount" :digits="fromDigits" :separator="shell.decimalSeparator.value" :disabled="viewOnly || !fromCurrency"
                       :invalid="f.invalid" :aria-describedby="f.describedBy" data-test="from-amount"/>
          <span class="mark" data-test="from-mark">{{ fromMark }}</span>
        </span>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.to_account')" :error="errors.toAccount">
        <PickerSelect :id="f.id" v-model="toAccount" state-key="account" :options="form.accountChoices.value" :empty-label="tr('picker.not_set')" browsable :disabled="viewOnly"
                      :invalid="f.invalid" :described-by="f.describedBy" data-test="to-account" @browse="browseAccount('to')"/>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.to_amount')" :error="errors.toAmount">
        <span class="amount-row">
          <AmountInput :id="f.id" v-model="toAmount" :digits="toDigits" :separator="shell.decimalSeparator.value" :disabled="viewOnly || !toCurrency"
                       :invalid="f.invalid" :aria-describedby="f.describedBy" data-test="to-amount"/>
          <span class="mark" data-test="to-mark">{{ toMark }}</span>
        </span>
      </FormField>
      <FormField v-slot="f" :label="tr('exchanges.field.note')">
        <input :id="f.id" v-model="note" type="text" autocomplete="off" :disabled="viewOnly" data-test="note">
      </FormField>
      <ul v-if="generalErrors.length > 0" class="general-error" role="alert" data-test="general-errors">
        <li v-for="(m, i) in generalErrors" :key="i">{{ m }}</li>
      </ul>
      <ViolationsDialog v-if="report.view.value" :title="report.view.value.title" :lines="report.view.value.lines" @close="report.close"/>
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
.exchange-form { min-width: 460px; }
.notice { margin: 0; color: var(--text-disabled); }
.amount-row { display: flex; align-items: center; gap: 8px; }
.amount-row .mark { min-width: 3em; white-space: nowrap; }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
