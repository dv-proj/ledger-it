<script setup lang="ts">
import {ref, useId} from 'vue'
import type {Account, AccountUsage} from '@/api/gen/account'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import ViolationsDialog from '@/dialogs/ViolationsDialog.vue'
import {useViolationReport} from '@/docform/violationReport'
import {useI18n} from '@/i18n'
import {TARGET_FIELD, useAccountDeleteForm} from './accountDelete'

// Диалог удаления используемого счета: сводка использования, предупреждения и счет, на который переносятся проводки, ссылки и субсчета
const props = defineProps<{ account: Account; usage: AccountUsage; accounts: readonly Account[] }>()
const emit = defineEmits<{ close: []; deleted: [targetId: string] }>()

const {t} = useI18n()
const form = useAccountDeleteForm(props)
const formId = useId()
const formEl = ref<HTMLElement | null>(null)
// Окно сводки нарушений после неудачного удаления
const report = useViolationReport({
  tr: t,
  captions: {header: {[TARGET_FIELD]: 'dialog.account_delete.field.target'}},
  items: () => form.violationItems.value,
  source: () => form.violations.value,
  root: () => formEl.value,
  titles: {post: 'dialog.account_delete.error_title'},
})

// Кнопка "...": окно счетов в режиме выбора; счета приходят через props (вкладка перечитывает их по ревизии)
const browse = useBrowse()
const browseTarget = (): Promise<void> => browse('accounts', () => undefined, (id) => { form.target.value = id })

// «Удалить»: подтверждение (без целевого счета - сразу запрос: backend вернет нарушение), затем удаление; при нарушениях - сводка
async function onDelete(): Promise<void> {
  if (form.busy.value) return
  if (form.target.value !== '' && !(await form.confirm())) return
  const targetId = await report.run(form.submit, 'post')
  if (targetId !== undefined) emit('deleted', targetId)
}
</script>

<template>
  <!-- Клавиши диалога не доходят до вкладки под ним (F7, F8 и т. п.) -->
  <BaseDialog :title="t('dialog.account_delete.dialog_title', {account: form.label.value})" resizable bounds-key="account_delete" alt-submit-on-ctrl-shift-enter
              @close="emit('close')" @alt-submit="onDelete" @keydown.stop>
    <form ref="formEl" :id="formId" class="delete-form" novalidate @submit.prevent>
      <h3 class="caption">{{ t('dialog.account_delete.usage') }}</h3>
      <table class="usage">
        <tbody>
        <tr v-for="x in form.usageRows.value" :key="x.key" data-test="usage-item">
          <td>{{ x.label }}</td>
          <td class="num">{{ x.count }}</td>
        </tr>
        </tbody>
      </table>
      <ul v-if="form.warnings.value.length > 0" class="warning" role="status" data-test="warnings">
        <li v-for="(m, i) in form.warnings.value" :key="i">{{ m }}</li>
      </ul>
      <FormField v-slot="f" :label="t('dialog.account_delete.field.target')" :error="form.targetError.value">
        <PickerSelect :id="f.id" v-model="form.target.value" state-key="account" :options="form.choices.value" browsable :invalid="f.invalid" :described-by="f.describedBy"
                      data-test="target" @browse="browseTarget"/>
      </FormField>
      <p class="transfer" data-test="transfer-text">{{ t('dialog.account_delete.transfer_text') }}</p>
      <ul v-if="form.generalErrors.value.length > 0" class="general-error" role="alert" data-test="general-errors">
        <li v-for="(m, i) in form.generalErrors.value" :key="i">{{ m }}</li>
      </ul>
      <ViolationsDialog v-if="report.view.value" :title="report.view.value.title" :lines="report.view.value.lines" @close="report.close"/>
    </form>
    <template #footer>
      <button type="button" class="btn" data-test="delete" :disabled="form.busy.value" :title="hotkeyHint(t, 'dialog.account_delete.hint.delete', 'Ctrl+Shift+Enter')"
              @click="onDelete">{{ t('dialog.delete') }}</button>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.delete-form { display: flex; flex-direction: column; gap: 4px; min-width: 480px; }
.caption { margin: 0; font-size: inherit; font-weight: 600; }
.usage { border-collapse: collapse; }
.usage td { padding: 2px 6px; border-bottom: 1px solid var(--border); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.transfer { margin: 4px 0 0; }
.warning { margin: 6px 0 0; padding-left: 18px; font-weight: 600; }
.general-error { margin: 6px 0; padding-left: 18px; color: var(--danger); }
</style>
