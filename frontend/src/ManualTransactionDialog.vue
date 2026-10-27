<script lang="ts" setup>
import {onMounted, reactive, ref} from 'vue'
import {errorText, TransactionResponse, transactionApi} from './api'
import AccountPicker from './AccountPicker.vue'
import AmountField from './AmountField.vue'
import {baseScale} from './api/cache'
import BaseDialog from './BaseDialog.vue'
import Icon from './Icon.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {counterparties} from './api/cache'
import {accountScale, filteredAccounts, loadAll} from './lookup'
import OperationResult from './OperationResult.vue'
import OpBaseBlock, {OpBaseForm} from './OpBaseBlock.vue'
import {today} from './format'
import {computed} from 'vue'
import {t} from './i18n'

// Ручная операция (Transaction.Create): шапка, вид (обычная / корректировка) и таблица проводок, как строки
// проводки в own-money: счёт, количество со знаком (+ дебет, − кредит) по scale commodity счёта, необязательная
// стоимость в базовой валюте (пусто — оценит API), контрагент строки и примечание. Баланс (SUM(value) = 0) проверяет API.
const emit = defineEmits<{ close: [], done: [] }>()

interface Row {
  account_id: string
  qty: string
  value: string
  counterparty_id: string
  memo: string
}

const blank = (): Row => ({account_id: '', qty: '', value: '', counterparty_id: '', memo: ''})
const base = reactive<OpBaseForm>({date: today(), counterparty_id: '0', description: '', dry_run: false})
const kind = ref('regular')
const rows = reactive<Row[]>([blank(), blank()])
const key = crypto.randomUUID()
const error = ref('')
const busy = ref(false)
const result = ref<TransactionResponse | null>(null)
const resultDry = ref(false)

onMounted(() => loadAll().catch(e => error.value = errorText(e)))

const accountList = computed(() => filteredAccounts({}))
const cpOptions = computed((): ListOption[] => (counterparties.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))
const scaleOf = (r: Row) => (r.account_id ? accountScale(r.account_id) : 2)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const dry = base.dry_run
    result.value = await transactionApi.create({
      op: {date: base.date, counterparty_id: base.counterparty_id || '0', description: base.description, idempotency_key: key, dry_run: dry},
      kind: kind.value,
      // Полностью пустые строки таблицы отбрасываются.
      postings: rows.filter(r => r.account_id || r.qty || r.value || r.memo).map(r => ({
        account_id: r.account_id || '0', qty: r.qty || '0', value: r.value === '' ? undefined : r.value,
        counterparty_id: r.counterparty_id || '0', memo: r.memo,
      })),
    })
    resultDry.value = dry
    if (!dry) emit('done')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

const finished = () => result.value !== null && !resultDry.value
</script>

<template>
  <BaseDialog name="txn-manual" icon="operations" full :title="t('txn.manual')" :busy="busy" :error="error" :close-only="finished()"
              :ok-label="base.dry_run ? t('op.calculate') : t('op.post')" @ok="submit" @cancel="emit('close')">
    <template v-if="!finished()">
      <OpBaseBlock v-model="base"/>
      <label for="mt-kind">{{ t('txn.kind') }}</label>
      <select id="mt-kind" v-model="kind">
        <option value="regular">{{ t('txn.kind.regular') }}</option>
        <option value="adjustment">{{ t('txn.kind.adjustment') }}</option>
      </select>
      <div class="lines">
        <table>
          <thead>
          <tr>
            <th>{{ t('account.code') }}</th>
            <th>{{ t('account.qty') }}</th>
            <th>{{ t('account.value') }}</th>
            <th>{{ t('op.counterparty') }}</th>
            <th>{{ t('txn.memo') }}</th>
            <th></th>
          </tr>
          </thead>
          <tbody>
          <tr v-for="(r, i) in rows" :key="i">
            <td class="acc"><AccountPicker v-model="r.account_id" :accounts="accountList" compact/></td>
            <td><AmountField v-model="r.qty" :scale="scaleOf(r)"/></td>
            <td><AmountField v-model="r.value" :scale="baseScale()"/></td>
            <td><ListPicker v-model="r.counterparty_id" :options="cpOptions" empty-value="" :empty-label="t('picker.none')"
                            :placeholder="t('picker.none')"/></td>
            <td><input v-model="r.memo" autocomplete="off"/></td>
            <td><button type="button" class="icon" @click="rows.splice(i, 1)"><Icon name="trash"/></button></td>
          </tr>
          </tbody>
        </table>
        <button type="button" @click="rows.push(blank())"><Icon name="plus"/>{{ t('op.addLine') }}</button>
        <p class="hint">{{ t('txn.manualHint') }}</p>
      </div>
    </template>
    <OperationResult v-if="result" :result="result" :dry-run="resultDry"/>
  </BaseDialog>
</template>

<style scoped>
.lines {
  grid-column: 1 / -1;
}

.lines table {
  width: 100%;
  border-collapse: collapse;
  margin-bottom: 0.5rem;
}

.lines th {
  padding: 0.2rem 0.4rem;
  color: var(--muted);
  font-weight: 500;
  text-align: left;
}

.lines td {
  padding: 0.15rem 0.2rem;
}

.acc {
  min-width: 10rem;
}

.icon {
  padding: 0.2rem 0.4rem;
}

.hint {
  margin: 0.4rem 0 0;
  color: var(--muted);
  font-size: 0.9rem;
}
</style>
