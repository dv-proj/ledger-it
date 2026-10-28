<script lang="ts" setup>
import {onMounted, reactive, ref} from 'vue'
import {errorText, Transaction, TransactionResponse, transactionApi} from './api'
import AccountPicker from './AccountPicker.vue'
import AmountField from './AmountField.vue'
import {baseScale} from './api/cache'
import BaseDialog from './BaseDialog.vue'
import Icon from './Icon.vue'
import CounterpartyPicker from './CounterpartyPicker.vue'
import KindSelect from './KindSelect.vue'
import {accountScale, filteredAccounts, loadAll} from './lookup'
import OperationResult from './OperationResult.vue'
import OpBaseBlock, {OpBaseForm} from './OpBaseBlock.vue'
import {today} from './format'
import {computed} from 'vue'
import {t} from './i18n'
import {docParams, useDocSubmit} from './draft'

// Ручная операция (Transaction.Create): шапка, вид (обычная / корректировка) и таблица проводок, как строки
// проводки в own-money: счёт, количество со знаком (+ дебет, − кредит) по scale commodity счёта, необязательная
// стоимость в базовой валюте (пусто — оценит API), контрагент строки и примечание. Баланс (SUM(value) = 0) проверяет API.
// «Записать» и draft (черновик для правки) — как в OperationDialog.
const props = defineProps<{ draft?: Transaction }>()
const emit = defineEmits<{ close: [], done: [] }>()

interface Row {
  account_id: string
  qty: string
  value: string
  counterparty_id: string
  memo: string
}

const blank = (): Row => ({account_id: '', qty: '', value: '', counterparty_id: '', memo: ''})
const src: Record<string, any> = (props.draft && docParams(props.draft)?.params) || {}
const id = (v: any) => (v === undefined || String(v) === '0' ? '' : String(v))
const base = reactive<OpBaseForm>({
  date: src.op?.date ?? props.draft?.date ?? today(), counterparty_id: src.op?.counterparty_id ?? '0',
  description: src.op?.description ?? '', dry_run: false,
})
const kind = ref<string>(src.kind || 'regular')
const rows = reactive<Row[]>(src.postings?.length
    ? src.postings.map((p: any): Row => ({account_id: id(p.account_id), qty: id(p.qty), value: p.value === undefined ? '' : String(p.value),
      counterparty_id: id(p.counterparty_id), memo: p.memo ?? ''}))
    : [blank(), blank()])
const doc = useDocSubmit(props.draft)
const error = ref('')
const busy = ref(false)
const result = ref<TransactionResponse | null>(null)
const resultDry = ref(false)

onMounted(() => loadAll().catch(e => error.value = errorText(e)))

const accountList = computed(() => filteredAccounts({}))
const scaleOf = (r: Row) => (r.account_id ? accountScale(r.account_id) : 2)

async function submit(save = false) {
  busy.value = true
  error.value = ''
  try {
    const dry = base.dry_run && !save
    const r = await transactionApi.create({
      op: {date: base.date, counterparty_id: base.counterparty_id || '0', description: base.description, ...doc.op(save, base.dry_run)},
      kind: kind.value,
      // Полностью пустые строки таблицы отбрасываются.
      postings: rows.filter(r => r.account_id || r.qty || r.value || r.memo).map(r => ({
        account_id: r.account_id || '0', qty: r.qty || '0', value: r.value === '' ? undefined : r.value,
        counterparty_id: r.counterparty_id || '0', memo: r.memo,
      })),
    })
    if (save) {
      doc.wasSaved(r)
      result.value = null
    } else {
      result.value = r
      resultDry.value = dry
    }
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
              :ok-label="base.dry_run ? t('op.calculate') : t('op.post')" :secondary-label="finished() ? undefined : t('op.save')"
              @ok="submit()" @secondary="submit(true)" @cancel="emit('close')">
    <template v-if="!finished()">
      <p v-if="doc.saved.value || doc.draftId.value !== '0'" class="draft-note">
        {{ doc.saved.value || t('txn.draftEditing', {id: doc.draftId.value}) }}</p>
      <OpBaseBlock v-model="base"/>
      <label for="mt-kind">{{ t('txn.kind') }}</label>
      <KindSelect id="mt-kind" v-model="kind" table="transaction_kinds" :filter="k => k.code === 'regular' || k.code === 'adjustment'"
                  @error="error = errorText($event)"/>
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
            <td><CounterpartyPicker v-model="r.counterparty_id" empty-value="" :empty-label="t('picker.none')"/></td>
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
.draft-note {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--muted);
}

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
