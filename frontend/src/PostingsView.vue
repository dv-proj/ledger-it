<script lang="ts" setup>
import type {Posting} from './api'
import {accountCode, accountName, commodityCode, qtyText, valueText} from './lookup'
import {formatDate} from './format'
import {t} from './i18n'

// Таблица проводок (результат операции, просмотр операции): счёт, количество по scale его commodity и стоимость
// в базовой валюте. showDate добавляет колонку даты.
defineProps<{ postings: Posting[], showDate?: boolean }>()
</script>

<template>
  <table class="postings">
    <thead>
    <tr>
      <th v-if="showDate">{{ t('op.date') }}</th>
      <th>{{ t('account.code') }}</th>
      <th>{{ t('account.name') }}</th>
      <th class="num">{{ t('account.qty') }}</th>
      <th>{{ t('account.commodity') }}</th>
      <th class="num">{{ t('account.value') }}</th>
      <th>{{ t('txn.memo') }}</th>
    </tr>
    </thead>
    <tbody>
    <tr v-for="p in postings" :key="p.id + '/' + p.line_no">
      <td v-if="showDate">{{ formatDate(p.date) }}</td>
      <td>{{ accountCode(p.account_id) }}</td>
      <td>{{ accountName(p.account_id) }}</td>
      <td class="num">{{ qtyText(p.account_id, p.qty) }}</td>
      <td class="muted">{{ commodityCode(p.commodity_id) }}</td>
      <td class="num">{{ valueText(p.value) }}</td>
      <td class="muted">{{ p.memo }}</td>
    </tr>
    </tbody>
  </table>
</template>

<style scoped>
.postings {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.9rem;
}

th {
  padding: 0.2rem 0.5rem;
  border-bottom: 1px solid var(--border);
  color: var(--muted);
  font-weight: 500;
  text-align: left;
  white-space: nowrap;
}

td {
  padding: 0.15rem 0.5rem;
  white-space: nowrap;
}

.num {
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.muted {
  color: var(--muted);
}
</style>
