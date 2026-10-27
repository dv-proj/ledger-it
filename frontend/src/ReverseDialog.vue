<script lang="ts" setup>
import {ref} from 'vue'
import {errorText, Transaction, transactionApi} from './api'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import {today} from './format'
import {t} from './i18n'

// Сторно операции (Transaction.Reverse): дата и описание (пустое описание подставит API).
const props = defineProps<{ txn: Transaction }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const date = ref(today())
const description = ref('')
const key = crypto.randomUUID()
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await transactionApi.reverse({id: props.txn.id, date: date.value, description: description.value, idempotency_key: key, dry_run: false})
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="txn-reverse" icon="operations" :title="t('txn.reverse', {id: txn.id})" :busy="busy" :error="error"
              @ok="submit" @cancel="emit('close')">
    <label for="rv-date">{{ t('txn.reverseDate') }}</label>
    <DateField id="rv-date" v-model="date"/>
    <label for="rv-desc">{{ t('op.description') }}</label>
    <input id="rv-desc" v-model="description" autocomplete="off"/>
  </BaseDialog>
</template>
