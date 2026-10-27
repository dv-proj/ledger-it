<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {errorText, priceApi} from './api'
import {baseScale, commodities, scaleOf} from './api/cache'
import AmountField from './AmountField.vue'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import {formatAmount, formatDate, today} from './format'
import ListPicker, {ListOption} from './ListPicker.vue'
import {loadAll} from './lookup'
import {t} from './i18n'

// Помощник оценки (Price.Convert): стоимость количества commodity по последней цене на дату; ничего не сохраняет.
const props = defineProps<{ commodityId?: string }>()
const emit = defineEmits<{ close: [] }>()

const commodity = ref(props.commodityId ?? '')
const qty = ref('')
const date = ref(today())
const resultText = ref('')
const error = ref('')
const busy = ref(false)

onMounted(() => loadAll().catch(e => error.value = errorText(e)))
const options = computed((): ListOption[] => (commodities.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))

async function submit() {
  busy.value = true
  error.value = ''
  resultText.value = ''
  try {
    const r = await priceApi.convert({commodity_id: commodity.value || '0', qty: qty.value || '0', date: date.value})
    resultText.value = formatAmount(r.value, baseScale()) +
        (r.price ? ` (${t('price.used', {date: formatDate(r.price.date)})})` : '')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="price-convert" icon="prices" :title="t('price.convert')" :busy="busy" :error="error" :ok-label="t('price.calc')"
              @ok="submit" @cancel="emit('close')">
    <label for="cv-com">{{ t('account.commodity') }}</label>
    <ListPicker id="cv-com" v-model="commodity" :options="options" empty-value="" :placeholder="t('account.chooseCommodity')"/>
    <label for="cv-qty">{{ t('account.qty') }}</label>
    <AmountField id="cv-qty" v-model="qty" :scale="scaleOf(commodity)"/>
    <label for="cv-date">{{ t('price.onDate') }}</label>
    <DateField id="cv-date" v-model="date"/>
    <template v-if="resultText">
      <label>{{ t('account.value') }}</label>
      <strong>{{ resultText }}</strong>
    </template>
  </BaseDialog>
</template>
