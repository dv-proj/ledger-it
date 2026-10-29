<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {errorText, Transaction, transactionApi} from './api'
import {counterparties} from './api/cache'
import AccountPicker from './AccountPicker.vue'
import ConfirmDialog from './ConfirmDialog.vue'
import DateField from './DateField.vue'
import {formatDate} from './format'
import Icon from './Icon.vue'
import KindSelect from './KindSelect.vue'
import CounterpartyPicker from './CounterpartyPicker.vue'
import {counterpartyName, filteredAccounts, loadAll, operationTypeName, txnKindName} from './lookup'
import ManualTransactionDialog from './ManualTransactionDialog.vue'
import OperationDialog from './OperationDialog.vue'
import PostingsView from './PostingsView.vue'
import ReverseDialog from './ReverseDialog.vue'
import TransactionHeaderDialog from './TransactionHeaderDialog.vue'
import TransactionViewDialog from './TransactionViewDialog.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'
import {canUnpost, docParams, MANUAL_METHOD, specOfMethod} from './draft'

// Вкладка «Журнал операций»: Transaction.List с фильтрами (период, счёт, контрагент, тип операции, вид) и
// страницами; проводки операции раскрываются строкой. Действия: просмотр (Transaction.Get), правка шапки,
// сторно, удаление, ручная операция и отмена проведения (Transaction.Unpost): операция становится черновиком и
// сразу открывается в диалоге своего документа для исправления. «Открыть» черновик — тот же диалог.
const props = defineProps<{ revision: number }>()
const PAGE = 50

const items = ref<Transaction[]>([])
const total = ref(0)
const offset = ref(0)
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const expanded = ref(new Set<string>())

const dateFrom = ref(0)
const dateTo = ref(0)
const account = ref('')
const counterparty = ref('')
const operationType = ref('')
const kind = ref('')

type Dialog = '' | 'view' | 'header' | 'reverse' | 'delete' | 'manual' | 'unpost' | 'edit'
const dialog = ref<Dialog>('')

async function load() {
  error.value = ''
  try {
    await loadAll()
    const r = await transactionApi.list({
      date_from: dateFrom.value, date_to: dateTo.value, account_id: account.value || '0', counterparty_id: counterparty.value || '0',
      operation_type: operationType.value, kind: kind.value, include_postings: true, page: {limit: PAGE, offset: offset.value},
    })
    items.value = r.items
    total.value = Number(r.total)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, () => { offset.value = 0; void load() })
// Смена фильтра возвращает на первую страницу.
watch([dateFrom, dateTo, account, counterparty, operationType, kind], () => { offset.value = 0; void load() })

const selected = computed(() => items.value.find(i => i.id === selectedId.value))
const accountList = computed(() => filteredAccounts({}))
const pages = computed(() => Math.max(Math.ceil(total.value / PAGE), 1))
const page = computed(() => Math.floor(offset.value / PAGE) + 1)

function toggle(id: string) {
  const s = new Set(expanded.value)
  if (!s.delete(id)) s.add(id)
  expanded.value = s
}

function go(delta: number) {
  offset.value = Math.max((page.value - 1 + delta) * PAGE, 0)
  void load()
}

async function reload() {
  dialog.value = ''
  await load()
}

const remove = async () => { await transactionApi.delete({id: selectedId.value}) }
const unpost = async () => { await transactionApi.unpost({id: selectedId.value}) }

// Черновик в диалоге документа (запоминается при открытии: после проведения список перечитывается):
// ручная операция или бизнес-операция по методу из параметров.
const editing = ref<Transaction | null>(null)
const draftMethod = computed(() => (editing.value && docParams(editing.value)?.method) || '')
const draftSpec = computed(() => specOfMethod(draftMethod.value))

function open(x: Transaction) {
  selectedId.value = x.id
  editing.value = x.is_draft && docParams(x) ? x : null
  dialog.value = editing.value ? 'edit' : 'view'
}

useHotkeys({
  Insert: () => { dialog.value = 'manual' },
  F2: () => { if (selected.value) dialog.value = 'header' },
  Enter: () => { if (selected.value) open(selected.value) },
  ' ': () => { if (selected.value) toggle(selected.value.id) },
  Delete: () => { if (selected.value) dialog.value = 'delete' },
  F5: load,
})

async function unposted() {
  await load()
  const x = selected.value
  if (x) open(x)
  else dialog.value = ''
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'manual'"><Icon name="plus"/>{{ t('txn.manual') }}</button>
      <button :disabled="!selected" title="Enter" @click="open(selected!)">{{ t('txn.open') }}</button>
      <button :disabled="!selected || !canUnpost(selected)" @click="dialog = 'unpost'"><Icon name="undo"/>{{ t('txn.unpostButton') }}</button>
      <button :disabled="!selected" title="F2" @click="dialog = 'header'"><Icon name="edit"/>{{ t('txn.editHeaderButton') }}</button>
      <button :disabled="!selected || selected.is_draft" @click="dialog = 'reverse'"><Icon name="undo"/>{{ t('txn.reverseButton') }}</button>
      <button :disabled="!selected" title="Delete" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <span class="sep"></span>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
    </div>
    <div class="filters">
      <span class="f"><label>{{ t('txn.from') }}</label><DateField v-model="dateFrom"/></span>
      <span class="f"><label>{{ t('txn.to') }}</label><DateField v-model="dateTo"/></span>
      <span class="f wide"><label>{{ t('txn.account') }}</label>
        <AccountPicker v-model="account" :accounts="accountList" :none-label="t('txn.any')"/></span>
      <span class="f wide"><label>{{ t('op.counterparty') }}</label>
        <CounterpartyPicker v-model="counterparty" empty-value="" :empty-label="t('txn.any')" :placeholder="t('txn.any')"/></span>
      <span class="f"><label>{{ t('txn.operationType') }}</label>
        <KindSelect v-model="operationType" table="operation_types" :empty-label="t('txn.any')"/></span>
      <span class="f"><label>{{ t('txn.kind') }}</label>
        <KindSelect v-model="kind" table="transaction_kinds" :empty-label="t('txn.any')"/></span>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'transactions'">
        <thead>
        <tr>
          <th data-col="twist"></th>
          <th data-col="id" class="num">#</th>
          <th data-col="date">{{ t('op.date') }}</th>
          <th data-col="operation">{{ t('txn.operationType') }}</th>
          <th data-col="kind">{{ t('txn.kind') }}</th>
          <th data-col="counterparty">{{ t('op.counterparty') }}</th>
          <th data-col="description">{{ t('op.description') }}</th>
        </tr>
        </thead>
        <tbody>
        <template v-for="x in items" :key="x.id">
          <tr :class="{selected: x.id === selectedId, draft: x.is_draft}" :title="x.is_draft ? t('txn.draft') : undefined"
              @click="selectedId = x.id" @dblclick="open(x)">
            <td class="twist" @click.stop="toggle(x.id)">{{ expanded.has(x.id) ? '▾' : '▸' }}</td>
            <td class="num">{{ x.id }}</td>
            <td>{{ formatDate(x.date) }}</td>
            <td>{{ x.is_draft ? '✎ ' : '' }}{{ operationTypeName(x.operation_type) }}</td>
            <td class="muted">{{ txnKindName(x.kind) }}</td>
            <td>{{ counterpartyName(x.counterparty_id) }}</td>
            <td class="wide">{{ x.description }}</td>
          </tr>
          <tr v-if="expanded.has(x.id)" class="postings-row">
            <td></td>
            <td colspan="6"><PostingsView :postings="x.postings"/></td>
          </tr>
        </template>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('txn.empty') }}</p>
    </div>
    <div class="pager">
      <button :disabled="page <= 1" @click="go(-1)">‹</button>
      <span>{{ t('txn.page', {page, pages, total}) }}</span>
      <button :disabled="page >= pages" @click="go(1)">›</button>
    </div>

    <ManualTransactionDialog v-if="dialog === 'manual'" @close="reload" @done="load"/>
    <TransactionViewDialog v-if="dialog === 'view' && selected" :id="selected.id" @close="dialog = ''"/>
    <TransactionHeaderDialog v-if="dialog === 'header' && selected" :txn="selected" @close="dialog = ''" @saved="reload"/>
    <ReverseDialog v-if="dialog === 'reverse' && selected" :txn="selected" @close="dialog = ''" @saved="reload"/>
    <ConfirmDialog v-if="dialog === 'unpost' && selected" :title="t('txn.unpostButton')" :action="unpost"
                   :message="t('txn.unpostConfirm', {id: selected.id})" @close="dialog = ''" @done="unposted"/>
    <ManualTransactionDialog v-if="dialog === 'edit' && draftMethod === MANUAL_METHOD" :draft="editing!" @close="reload" @done="load"/>
    <OperationDialog v-else-if="dialog === 'edit' && draftSpec" :spec="draftSpec" :draft="editing!" @close="reload" @done="load"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('txn.deleteConfirm', {id: selected.id})" @close="dialog = ''" @done="reload"/>
  </div>
</template>

<style scoped>
.filters {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem 1rem;
  padding: 0.4rem 0.75rem;
  border-bottom: 1px solid var(--border);
}

.f {
  display: flex;
  flex-direction: column;
  min-width: 9rem;
}

.f.wide {
  min-width: 14rem;
}

.f label {
  color: var(--muted);
  font-size: 0.8rem;
}

.draft td {
  font-style: italic;
  color: var(--muted);
}

.twist {
  width: 1.5rem;
  color: var(--muted);
  cursor: pointer;
}

.postings-row td {
  padding-bottom: 0.5rem;
  background: var(--bg);
}

.pager {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 1rem;
  padding: 0.3rem;
  border-top: 1px solid var(--border);
}
</style>
