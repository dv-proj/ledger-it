<script setup lang="ts">
import {computed} from 'vue'
import type {AccountRef} from '@/api/gen/common'
import {ExpenseOnPurchase, type ItemGroup} from '@/api/gen/itemgroup'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fullCodeText} from './groupOptions'

// Панель только для чтения: настройки выбранной группы номенклатуры, собственные и действующие значения.
// Источник унаследованного значения API не отдает, поэтому показывается только пометка "унаследовано".
const props = defineProps<{ group?: ItemGroup | null; groups: readonly ItemGroup[] }>()

const {t} = useI18n()
const shell = useShell()

interface DetailRow {
  key: string
  label: string
  own: string
  effective: string
}

const isSet = (a: AccountRef | undefined): a is AccountRef => !!a && a.id !== '0'
const accountText = (a: AccountRef): string => `${fullCodeText(a.full_code, shell.codeSeparator.value)} ${a.name}`.trim()
const withInherited = (text: string): string => `${text} (${t('item_groups.details.inherited')})`

const parentText = computed(() => {
  const g = props.group
  if (!g) return ''
  const parent = g.parent_id !== '0' ? props.groups.find((p) => p.id === g.parent_id) : undefined
  return parent ? `${fullCodeText(parent.full_code, shell.codeSeparator.value)} ${parent.name}`.trim() : t('item_groups.parent.top')
})

// Строка счета: действующее значение у группы без своего счета помечается как унаследованное
function accountRow(key: string, label: string, own: AccountRef | undefined, effective: AccountRef | undefined): DetailRow {
  const notSet = t('item_groups.details.not_set')
  const effectiveText = isSet(effective) ? (isSet(own) ? accountText(effective) : withInherited(accountText(effective))) : notSet
  return {key, label, own: isSet(own) ? accountText(own) : notSet, effective: effectiveText}
}

// Строка признака "сразу в расход": "наследовать" - собственное значение не задано, действующее помечается как унаследованное
function flagRow(g: ItemGroup): DetailRow {
  const own = g.expense_on_purchase
  const inherit = own === ExpenseOnPurchase.EXPENSE_ON_PURCHASE_UNSPECIFIED
  const ownKey = inherit ? 'inherit' : own === ExpenseOnPurchase.EXPENSE_ON_PURCHASE_YES ? 'yes' : 'no'
  const effective = t(g.expense_on_purchase_effective ? 'item_groups.expense_on_purchase.yes' : 'item_groups.expense_on_purchase.no')
  return {key: 'expense-on-purchase', label: t('item_groups.field.expense_on_purchase'), own: t(`item_groups.expense_on_purchase.${ownKey}`),
    effective: inherit ? withInherited(effective) : effective}
}

const rows = computed<DetailRow[]>(() => {
  const g = props.group
  if (!g) return []
  return [
    accountRow('default-account', t('item_groups.field.default_account'), g.default_account, g.default_account_effective),
    flagRow(g),
    accountRow('expense-account', t('item_groups.field.expense_account'), g.expense_account, g.expense_account_effective),
    accountRow('income-account', t('item_groups.field.income_account'), g.income_account, g.income_account_effective),
    accountRow('cost-account', t('item_groups.field.cost_account'), g.cost_account, g.cost_account_effective),
  ]
})
</script>

<template>
  <section class="group-details" data-test="group-details" :aria-label="t('item_groups.details.title')">
    <h3 class="title">{{ t('item_groups.details.title') }}</h3>
    <p v-if="!group" class="empty" data-test="details-empty">{{ t('item_groups.details.empty') }}</p>
    <template v-else>
      <dl class="general">
        <dt>{{ t('item_groups.field.full_code') }}</dt>
        <dd data-test="details-full-code">{{ fullCodeText(group.full_code, shell.codeSeparator.value) }}</dd>
        <dt>{{ t('item_groups.field.name') }}</dt>
        <dd data-test="details-name">{{ group.name }}</dd>
        <dt>{{ t('item_groups.field.parent') }}</dt>
        <dd data-test="details-parent">{{ parentText }}</dd>
        <dt>{{ t('item_groups.field.has_items') }}</dt>
        <dd data-test="details-has-items">{{ t(group.has_items ? 'item_groups.details.yes' : 'item_groups.details.no') }}</dd>
      </dl>
      <table class="settings">
        <thead>
        <tr>
          <th>{{ t('item_groups.details.col.setting') }}</th>
          <th>{{ t('item_groups.details.col.own') }}</th>
          <th>{{ t('item_groups.details.col.effective') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="row in rows" :key="row.key" :data-test="`details-${row.key}`">
          <td>{{ row.label }}</td>
          <td>{{ row.own }}</td>
          <td>{{ row.effective }}</td>
        </tr>
        </tbody>
      </table>
    </template>
  </section>
</template>

<style scoped>
.group-details { flex: none; max-height: 45%; overflow: auto; border-top: 1px solid var(--border); padding-top: 6px; }
.title { margin: 0 0 4px; font-size: inherit; font-weight: 600; }
.empty { margin: 0; color: var(--text-disabled); }
.general { display: grid; grid-template-columns: max-content 1fr; gap: 2px 12px; margin: 0 0 6px; }
.general dt { color: var(--text-disabled); }
.general dd { margin: 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.settings { width: 100%; border-collapse: collapse; }
.settings th, .settings td { padding: 2px 8px; text-align: left; border-bottom: 1px solid var(--border); }
.settings th { background: var(--chrome-bg); }
</style>
