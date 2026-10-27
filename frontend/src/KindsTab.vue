<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {errorText, KindItem} from './api'
import {kinds} from './api/cache'
import {t} from './i18n'

// Вкладка «Значения перечислений»: просмотр справочных таблиц (Dictionary.ListKinds), только чтение.
defineProps<{ revision: number }>()

const tables = [
  'account_types', 'account_roles', 'account_purpose_kinds', 'commodity_kinds', 'counterparty_kinds',
  'transaction_kinds', 'operation_types', 'period_statuses', 'system_account_codes', 'setting_keys', 'setting_value_types',
]
const table = ref(tables[0])
const items = ref<KindItem[]>([])
const error = ref('')

async function load() {
  error.value = ''
  try {
    items.value = await kinds(table.value).get()
  } catch (e) {
    error.value = errorText(e)
  }
}

onMounted(load)
watch(table, load)

// Остальные колонки таблицы — по ключам extra первой строки.
const extraKeys = computed(() => Object.keys(items.value[0]?.extra ?? {}))
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <select v-model="table" class="tbl">
        <option v-for="x in tables" :key="x" :value="x">{{ t('kinds.' + x) }} ({{ x }})</option>
      </select>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap">
      <table v-if="items.length" v-col-widths="'kinds'">
        <thead>
        <tr>
          <th data-col="code">{{ t('dict.code') }}</th>
          <th data-col="name">{{ t('dict.name') }}</th>
          <th data-col="sort" class="num">{{ t('kinds.sort') }}</th>
          <th v-for="k in extraKeys" :key="k">{{ k }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="i in items" :key="i.code">
          <td>{{ i.code }}</td>
          <td>{{ i.name }}</td>
          <td class="num">{{ i.sort_order }}</td>
          <td v-for="k in extraKeys" :key="k" class="muted">{{ i.extra[k] }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else class="empty">{{ t('dict.empty') }}</p>
    </div>
  </div>
</template>

<style scoped>
.tbl {
  padding: 0.2rem 0.5rem;
}
</style>
