<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {errorText, Transaction, transactionApi} from './api'
import {counterparties} from './api/cache'
import BaseDialog from './BaseDialog.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Правка шапки операции (Transaction.UpdateHeader): описание и контрагент; проводки не меняются.
const props = defineProps<{ txn: Transaction }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const description = ref(props.txn.description)
const counterparty = ref(props.txn.counterparty_id)
const error = ref('')
const busy = ref(false)

onMounted(() => counterparties.get().catch(e => error.value = errorText(e)))
const options = computed((): ListOption[] => (counterparties.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await transactionApi.updateHeader({
      id: props.txn.id,
      description: description.value !== props.txn.description ? description.value : undefined,
      counterparty_id: counterparty.value !== props.txn.counterparty_id ? counterparty.value || '0' : undefined,
    })
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="txn-header" icon="operations" :title="t('txn.editHeader', {id: txn.id})" :busy="busy" :error="error"
              @ok="submit" @cancel="emit('close')">
    <label>{{ t('op.counterparty') }}</label>
    <ListPicker v-model="counterparty" :options="options" empty-value="0" :empty-label="t('picker.none')" :placeholder="t('picker.none')"/>
    <label for="th-desc">{{ t('op.description') }}</label>
    <input id="th-desc" v-model="description" autocomplete="off"/>
  </BaseDialog>
</template>
