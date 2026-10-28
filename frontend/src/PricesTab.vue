<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {errorText, Price, priceApi} from './api'
import {baseScale, commodities, scaleOf} from './api/cache'
import ConfirmDialog from './ConfirmDialog.vue'
import ConvertDialog from './ConvertDialog.vue'
import DateField from './DateField.vue'
import {formatAmount, formatDate} from './format'
import Icon from './Icon.vue'
import CommodityPicker from './CommodityPicker.vue'
import {commodityCode, loadAll} from './lookup'
import PriceDialog from './PriceDialog.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'

// Вкладка «Цены»: Price.List по единице учёта и периоду; Price.Set (создание и изменение), Price.Delete и
// помощник оценки Price.Convert. Цена — за qty минимальных единиц commodity столько-то value базовой валюты.
const props = defineProps<{ revision: number }>()

const items = ref<Price[]>([])
const commodity = ref('')
const dateFrom = ref(0)
const dateTo = ref(0)
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const dialog = ref<'' | 'create' | 'edit' | 'delete' | 'convert'>('')

async function load() {
  error.value = ''
  try {
    await loadAll()
    items.value = (await priceApi.list({commodity_id: commodity.value || '0', date_from: dateFrom.value, date_to: dateTo.value})).items
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, load)
watch([commodity, dateFrom, dateTo], load)

const selected = computed(() => items.value.find(i => i.id === selectedId.value))
const remove = async () => { await priceApi.delete({commodity_id: selected.value!.commodity_id, date: selected.value!.date}) }

useHotkeys({
  Insert: () => { dialog.value = 'create' },
  F2: () => { if (selected.value) dialog.value = 'edit' },
  Enter: () => { if (selected.value) dialog.value = 'edit' },
  Delete: () => { if (selected.value) dialog.value = 'delete' },
  F5: load,
})

async function reload() {
  dialog.value = ''
  await load()
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'create'"><Icon name="plus"/>{{ t('action.create') }}</button>
      <button :disabled="!selected" title="F2" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button :disabled="!selected" title="Delete" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <button @click="dialog = 'convert'">{{ t('price.convert') }}</button>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
      <span class="sep"></span>
      <span class="flt"><CommodityPicker v-model="commodity" empty-value="" :empty-label="t('txn.any')" :placeholder="t('txn.any')"/></span>
      <span class="flt"><DateField v-model="dateFrom"/></span>
      <span class="flt"><DateField v-model="dateTo"/></span>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'prices'">
        <thead>
        <tr>
          <th data-col="commodity">{{ t('account.commodity') }}</th>
          <th data-col="date">{{ t('op.date') }}</th>
          <th data-col="qty" class="num">{{ t('price.qty') }}</th>
          <th data-col="value" class="num">{{ t('price.value') }}</th>
          <th data-col="source">{{ t('price.source') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="p in items" :key="p.id" :class="{selected: p.id === selectedId}" @click="selectedId = p.id"
            @dblclick="selectedId = p.id; dialog = 'edit'">
          <td>{{ commodityCode(p.commodity_id) }}</td>
          <td>{{ formatDate(p.date) }}</td>
          <td class="num">{{ formatAmount(p.qty, scaleOf(p.commodity_id)) }}</td>
          <td class="num">{{ formatAmount(p.value, baseScale()) }}</td>
          <td class="muted">{{ p.source }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <PriceDialog v-if="dialog === 'create'" :commodity-id="commodity" @close="dialog = ''" @saved="reload"/>
    <PriceDialog v-if="dialog === 'edit' && selected" :price="selected" @close="dialog = ''" @saved="reload"/>
    <ConvertDialog v-if="dialog === 'convert'" :commodity-id="commodity" @close="dialog = ''"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('price.deleteConfirm', {commodity: commodityCode(selected.commodity_id), date: formatDate(selected.date)})"
                   @close="dialog = ''" @done="reload"/>
  </div>
</template>

<style scoped>
.flt {
  width: 11rem;
}
</style>
