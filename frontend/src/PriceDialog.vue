<script lang="ts" setup>
import {computed, onMounted, ref} from 'vue'
import {errorText, Price, priceApi} from './api'
import {baseScale, commodities, scaleOf, settings} from './api/cache'
import AmountField from './AmountField.vue'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {loadAll} from './lookup'
import {today} from './format'
import {t} from './i18n'

// Запись цены (Price.Set, upsert по единице учёта и дате): за qty минимальных единиц commodity — value минимальных
// единиц базовой валюты. price — изменяемая цена; commodityId — предустановленная единица учёта.
const props = defineProps<{ price?: Price, commodityId?: string }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const commodity = ref(props.price?.commodity_id ?? props.commodityId ?? '')
const date = ref(props.price?.date ?? today())
// По умолчанию цена за одну единицу commodity (10^scale минимальных единиц).
const qty = ref(props.price?.qty ?? '')
const value = ref(props.price?.value ?? '')
const source = ref(props.price?.source ?? 'manual')
const error = ref('')
const busy = ref(false)

onMounted(async () => {
  try {
    await loadAll()
    if (!props.price && commodity.value && !qty.value) qty.value = String(10 ** scaleOf(commodity.value))
  } catch (e) {
    error.value = errorText(e)
  }
})

const baseId = computed(() => settings.data.value?.find(s => s.key === 'base_commodity_id')?.value)
const options = computed((): ListOption[] => (commodities.data.value ?? []).filter(c => c.id !== baseId.value).map(c => ({value: c.id, code: c.code, title: c.name})))

function onCommodity() {
  if (!props.price && commodity.value) qty.value = String(10 ** scaleOf(commodity.value))
}

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await priceApi.set({commodity_id: commodity.value || '0', date: date.value, qty: qty.value || '0', value: value.value || '0', source: source.value})
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="price" icon="prices" :title="t(price ? 'price.edit' : 'price.create')" :busy="busy" :error="error" @ok="submit"
              @cancel="emit('close')">
    <label for="pr-com">{{ t('account.commodity') }}</label>
    <ListPicker id="pr-com" v-model="commodity" :options="options" empty-value="" :placeholder="t('account.chooseCommodity')"
                @update:model-value="onCommodity"/>
    <label for="pr-date">{{ t('op.date') }}</label>
    <DateField id="pr-date" v-model="date"/>
    <label for="pr-qty">{{ t('price.qty') }}</label>
    <AmountField id="pr-qty" v-model="qty" :scale="scaleOf(commodity)"/>
    <label for="pr-val">{{ t('price.value') }}</label>
    <AmountField id="pr-val" v-model="value" :scale="baseScale()"/>
    <label for="pr-src">{{ t('price.source') }}</label>
    <input id="pr-src" v-model="source" autocomplete="off"/>
  </BaseDialog>
</template>
