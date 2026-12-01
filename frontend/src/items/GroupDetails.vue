<script setup lang="ts">
import {computed} from 'vue'
import type {AccountRef} from '@/api/gen/common'
import type {ItemGroup} from '@/api/gen/itemgroup'
import {useEnums} from '@/enums/store'
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fullCodeText} from './groupOptions'

// Панель только для чтения: действующие настройки выбранной группы номенклатуры (параметр и значение).
const props = defineProps<{ group?: ItemGroup | null }>()

const {t} = useI18n()
const shell = useShell()
const enums = useEnums()

interface DetailRow {
  key: string
  label: string
  value: string
}

const accountText = (a: AccountRef | undefined): string =>
  !a || a.id === '0' ? t('item_groups.details.not_set') : `${fullCodeText(a.full_code, shell.codeSeparator.value)} ${a.name}`.trim()

const rows = computed<DetailRow[]>(() => {
  const g = props.group
  if (!g) return []
  return [
    {key: 'expense-on-purchase', label: t('item_groups.field.expense_on_purchase'),
      value: t(g.expense_on_purchase_effective ? 'item_groups.expense_on_purchase.yes' : 'item_groups.expense_on_purchase.no')},
    {key: 'expense-account', label: t('item_groups.field.expense_account'), value: accountText(g.expense_account_effective)},
    {key: 'income-account', label: t('item_groups.field.income_account'), value: accountText(g.income_account_effective)},
    {key: 'cost-account', label: t('item_groups.field.cost_account'), value: accountText(g.cost_account_effective)},
    // Без заданного у группы и предков действует средняя
    {key: 'cost-method', label: t('item_groups.field.cost_method'), value: enums.costMethodLabel(g.cost_method_effective_id || 'average')},
  ]
})
</script>

<template>
  <section class="group-details" data-test="group-details" :aria-label="t('item_groups.details.title')">
    <h3 class="title">{{ t('item_groups.details.title') }}</h3>
    <p v-if="!group" class="empty" data-test="details-empty">{{ t('item_groups.details.empty') }}</p>
    <table v-else class="settings">
      <thead>
      <tr>
        <th>{{ t('item_groups.details.col.setting') }}</th>
        <th>{{ t('item_groups.details.col.effective') }}</th>
      </tr>
      </thead>
      <tbody>
      <tr v-for="row in rows" :key="row.key" :data-test="`details-${row.key}`">
        <td>{{ row.label }}</td>
        <td>{{ row.value }}</td>
      </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.group-details { flex: none; max-height: 45%; overflow: auto; border-top: 1px solid var(--border); padding-top: 6px; }
.title { margin: 0 0 4px; font-size: inherit; font-weight: 600; }
.empty { margin: 0; color: var(--text-disabled); }
.settings { width: 100%; border-collapse: collapse; }
.settings th, .settings td { padding: 2px 8px; text-align: left; border-bottom: 1px solid var(--border); }
.settings th { background: var(--chrome-bg); }
</style>
