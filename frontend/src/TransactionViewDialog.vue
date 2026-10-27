<script lang="ts" setup>
import {onMounted, ref} from 'vue'
import {errorText, Transaction, transactionApi} from './api'
import BaseDialog from './BaseDialog.vue'
import {formatDate, formatDateTime} from './format'
import {counterpartyName, loadAll, operationTypeName, txnKindName} from './lookup'
import PostingsView from './PostingsView.vue'
import {t} from './i18n'

// Просмотр операции (Transaction.Get) только для чтения: шапка и проводки.
const props = defineProps<{ id: string }>()
const emit = defineEmits<{ close: [] }>()

const txn = ref<Transaction | null>(null)
const error = ref('')

onMounted(async () => {
  try {
    await loadAll()
    txn.value = await transactionApi.get({id: props.id})
  } catch (e) {
    error.value = errorText(e)
  }
})
</script>

<template>
  <BaseDialog name="txn-view" icon="operations" wide :title="t('txn.view', {id})" close-only :error="error" @cancel="emit('close')">
    <template v-if="txn">
      <label>{{ t('op.date') }}</label><span>{{ formatDate(txn.date) }}</span>
      <label>{{ t('txn.kind') }}</label><span>{{ txnKindName(txn.kind) }}</span>
      <label>{{ t('txn.operationType') }}</label><span>{{ operationTypeName(txn.operation_type) }}</span>
      <label>{{ t('op.counterparty') }}</label><span>{{ counterpartyName(txn.counterparty_id) }}</span>
      <label>{{ t('op.description') }}</label><span>{{ txn.description }}</span>
      <label v-if="txn.reverses_txn_id !== '0'">{{ t('txn.reverses') }}</label>
      <span v-if="txn.reverses_txn_id !== '0'">#{{ txn.reverses_txn_id }}</span>
      <label>{{ t('txn.created') }}</label><span>{{ formatDateTime(txn.created_at) }}</span>
      <div class="full"><PostingsView :postings="txn.postings"/></div>
    </template>
  </BaseDialog>
</template>

<style scoped>
.full {
  grid-column: 1 / -1;
  overflow-x: auto;
}
</style>
