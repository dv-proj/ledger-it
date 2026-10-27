<script lang="ts" setup>
import {computed, onMounted, reactive, ref, watch} from 'vue'
import {errorText} from './api'
import {counterparties, commodities, warehouses} from './api/cache'
import AccountPicker from './AccountPicker.vue'
import DateField from './DateField.vue'
import FlagField from './FlagField.vue'
import KindSelect from './KindSelect.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {accountScale, filteredAccounts, loadAll} from './lookup'
import {formatAmount} from './format'
import {reportById, ReportResult} from './reports'
import {t} from './i18n'

// Вкладка отчёта по описанию из reports.ts: параметры, кнопка «Сформировать», таблица с отступом дерева по depth
// (display_code), итоговые строки и предупреждения API. Отчёт строится только по кнопке (и при открытии вкладки).
const props = defineProps<{ report: string, revision: number }>()

const def = computed(() => reportById(props.report)!)
const params = reactive<Record<string, any>>({})
const result = ref<ReportResult | null>(null)
const error = ref('')
const busy = ref(false)

for (const p of def.value.params) {
  params[p.key] = p.init ? p.init() : p.type === 'date' ? 0 : p.type === 'flag' ? false : ''
}

onMounted(async () => {
  try {
    await loadAll()
  } catch (e) {
    error.value = errorText(e)
  }
  await run()
})
watch(() => props.revision, run)

async function run() {
  busy.value = true
  error.value = ''
  try {
    const r = await def.value.run(params)
    // Карточка счёта: количество по scale commodity счёта.
    if (props.report === 'account_ledger') {
      const s = accountScale(params.account_id)
      for (const row of r.rows) {
        row.qtyText = formatAmount(row.qty, s)
        row.runningQtyText = formatAmount(row.running_qty, s)
      }
    }
    result.value = r
  } catch (e) {
    error.value = errorText(e)
    result.value = null
  } finally {
    busy.value = false
  }
}

const toOptions = (list: { id: string, code: string, name: string }[] | undefined): ListOption[] => (list ?? []).map(c => ({value: c.id, code: c.code, title: c.name}))
const accountList = computed(() => filteredAccounts({}))
</script>

<template>
  <div class="rt">
    <div class="toolbar params">
      <span v-for="p in def.params" :key="p.key" class="p">
        <label v-if="p.type !== 'flag'">{{ t(p.label) }}</label>
        <DateField v-if="p.type === 'date'" v-model="params[p.key]"/>
        <AccountPicker v-else-if="p.type === 'account'" v-model="params[p.key]" :accounts="accountList"/>
        <FlagField v-else-if="p.type === 'flag'" v-model="params[p.key]" :label="t(p.label)"/>
        <ListPicker v-else-if="p.type === 'warehouse'" v-model="params[p.key]" :options="toOptions(warehouses.data.value)"
                    empty-value="" :empty-label="t('txn.any')" :placeholder="t('txn.any')"/>
        <ListPicker v-else-if="p.type === 'counterparty'" v-model="params[p.key]" :options="toOptions(counterparties.data.value)"
                    empty-value="" :empty-label="t('txn.any')" :placeholder="t('txn.any')"/>
        <ListPicker v-else-if="p.type === 'commodity'" v-model="params[p.key]" :options="toOptions(commodities.data.value)"
                    empty-value="" :empty-label="t('txn.any')" :placeholder="t('txn.any')"/>
        <KindSelect v-else-if="p.type === 'commodity_kind'" v-model="params[p.key]" table="commodity_kinds" :empty-label="t('txn.any')"/>
        <KindSelect v-else-if="p.type === 'counterparty_kind'" v-model="params[p.key]" table="counterparty_kinds" :empty-label="t('txn.any')"/>
      </span>
      <button class="primary" :disabled="busy" @click="run">{{ t('report.run') }}</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div v-if="result?.summary?.length || result?.warnings?.length" class="summary">
      <div v-for="[label, text] in result.summary ?? []" :key="label"><span class="lbl">{{ label }}:</span> <strong>{{ text }}</strong></div>
      <div v-for="w in result.warnings ?? []" :key="w" class="warn">{{ w }}</div>
    </div>
    <div class="table-wrap" tabindex="0">
      <table v-if="result?.rows.length" v-col-widths="'report-' + report">
        <thead>
        <tr>
          <th v-for="(c, i) in def.columns" :key="i" :data-col="'c' + i" :class="{num: c.num}">{{ t(c.title) }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="(r, ri) in result.rows" :key="ri" :class="{group: def.isGroup?.(r)}">
          <td v-for="(c, i) in def.columns" :key="i" :class="{num: c.num}">
            <span v-if="c.depth" :style="{paddingLeft: c.depth(r) * 1.1 + 'rem'}"></span>{{ c.get(r) }}
          </td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="result && def.columns.length" class="empty">{{ t('dict.empty') }}</p>
    </div>
  </div>
</template>

<style scoped>
.params {
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 0.5rem 1rem;
}

.p {
  display: flex;
  flex-direction: column;
  min-width: 9rem;
}

.p label {
  color: var(--muted);
  font-size: 0.8rem;
}

.summary {
  padding: 0.4rem 0.75rem;
  border-bottom: 1px solid var(--border);
}

.lbl {
  color: var(--muted);
}

.warn {
  color: var(--danger-text);
}

tr.group td {
  font-weight: 600;
}
</style>
