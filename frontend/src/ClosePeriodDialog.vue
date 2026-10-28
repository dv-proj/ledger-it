<script lang="ts" setup>
import {ref} from 'vue'
import {ClosePeriodResponse, errorText, Period, periodApi} from './api'
import BaseDialog from './BaseDialog.vue'
import FlagField from './FlagField.vue'
import {formatDate} from './format'
import {t} from './i18n'

// Закрытие периода (Period.Close): по желанию с переоценкой валютных счетов на конец периода. После закрытия
// показываются созданные операции и предупреждения (например, нет цены при переоценке).
const props = defineProps<{ period: Period }>()
const emit = defineEmits<{ close: [], done: [] }>()

const revalue = ref(true)
const error = ref('')
const busy = ref(false)
const result = ref<ClosePeriodResponse | null>(null)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    result.value = await periodApi.close({id: props.period.id, revalue_currencies: revalue.value})
    emit('done')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="period-close" icon="periods" :title="t('period.closeTitle')" :busy="busy" :error="error" :close-only="!!result"
              :ok-label="t('period.close')" @ok="submit" @cancel="emit('close')">
    <label>{{ t('period.title') }}</label>
    <span>{{ formatDate(period.date_from) }} — {{ formatDate(period.date_to) }}</span>
    <template v-if="!result">
      <span></span>
      <FlagField v-model="revalue" :label="t('period.revalue')"/>
    </template>
    <div v-else class="res">
      <p>{{ t('period.closed') }}</p>
      <p v-if="result.closing_txn_id !== '0'">{{ t('period.closingTxn', {id: result.closing_txn_id}) }}</p>
      <p v-if="result.revaluation_txn_id !== '0'">{{ t('period.revaluationTxn', {id: result.revaluation_txn_id}) }}</p>
      <ul v-if="result.warnings.length" class="warn">
        <li v-for="w in result.warnings" :key="w">{{ w }}</li>
      </ul>
    </div>
  </BaseDialog>
</template>

<style scoped>
.res {
  grid-column: 1 / -1;
}

.res p {
  margin: 0 0 0.3rem;
}

.warn {
  color: var(--danger-text);
}
</style>
