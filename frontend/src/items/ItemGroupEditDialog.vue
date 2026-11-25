<script setup lang="ts">
import {computed, useId} from 'vue'
import type {ItemGroup} from '@/api/gen/itemgroup'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {limitGroupCode, useItemGroupForm} from './groupForm'

// Редактор группы номенклатуры: создание (group не задана) или изменение; смена родителя переподчиняет узел вместе с поддеревом
const props = defineProps<{
  group?: ItemGroup
  items: readonly ItemGroup[]
  // Родитель новой группы
  parentId?: string
  // Перечитать список групп (после работы с окном справочника групп)
  reloadGroups?: () => Promise<void>
}>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useItemGroupForm(props, () => props.items)
const {parent, code, name, defaultAccount, expenseFlag, expenseAccount, incomeAccount, expenseFlagHint, expenseAccountHint, incomeAccountHint, accountChoices, accountHint, fullCode, parentOptions, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника в режиме выбора; после него список перечитывается, выбранная группа подставляется в поле
const browse = useBrowse()
const browseParent = (): Promise<void> => browse('itemGroups', async () => void (await props.reloadGroups?.()), (id) => (parent.value = id))

const browseAccount = (): Promise<void> => browse('accounts', form.reloadAccounts, (id) => (defaultAccount.value = id))
const browseExpenseAccount = (): Promise<void> => browse('accounts', form.reloadAccounts, (id) => (expenseAccount.value = id))
const browseIncomeAccount = (): Promise<void> => browse('accounts', form.reloadAccounts, (id) => (incomeAccount.value = id))

const saveLabel = computed(() => `${tr('dialog.save')} (Ctrl+Enter)`)

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onCodeInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitGroupCode(input.value)
  if (limited !== input.value) input.value = limited
  code.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="group ? tr('dialog.item_group_edit.title_edit') : tr('dialog.item_group_edit.title_new')" resizable bounds-key="item_group_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="item-group-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('item_groups.field.parent')" :error="errors.parent">
        <PickerSelect :id="f.id" v-model="parent" state-key="item_group" :options="parentOptions" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="parent" @browse="browseParent"/>
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.code')" :error="errors.code">
        <input :id="f.id" :value="code" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onCodeInput">
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.full_code')">
        <input :id="f.id" :value="fullCode" type="text" readonly tabindex="-1" data-test="full-code">
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.default_account')" :error="errors.defaultAccount" :hint="accountHint">
        <PickerSelect :id="f.id" v-model="defaultAccount" :options="accountChoices" :empty-label="tr('item_groups.default_account.none')" :invalid="f.invalid" :described-by="f.describedBy" browsable data-test="default-account" @browse="browseAccount"/>
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.expense_on_purchase')" :error="errors.expenseOnPurchase" :hint="expenseFlagHint">
        <select :id="f.id" v-model="expenseFlag" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" data-test="expense-on-purchase">
          <option value="inherit">{{ tr('item_groups.expense_on_purchase.inherit') }}</option>
          <option value="yes">{{ tr('item_groups.expense_on_purchase.yes') }}</option>
          <option value="no">{{ tr('item_groups.expense_on_purchase.no') }}</option>
        </select>
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.expense_account')" :error="errors.expenseAccount" :hint="expenseAccountHint">
        <PickerSelect :id="f.id" v-model="expenseAccount" :options="accountChoices" :empty-label="tr('item_groups.expense_account.none')" :invalid="f.invalid" :described-by="f.describedBy" browsable data-test="expense-account" @browse="browseExpenseAccount"/>
      </FormField>
      <FormField v-slot="f" :label="tr('item_groups.field.income_account')" :error="errors.incomeAccount" :hint="incomeAccountHint">
        <PickerSelect :id="f.id" v-model="incomeAccount" :options="accountChoices" :empty-label="tr('item_groups.income_account.none')" :invalid="f.invalid" :described-by="f.describedBy" browsable data-test="income-account" @browse="browseIncomeAccount"/>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveLabel">{{ saveLabel }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.item-group-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
