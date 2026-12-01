<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted} from 'vue'
import {useBrowse} from '@/catalog/browse'
import PickerSelect from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {useI18n} from '@/i18n'
import {whileTabShown} from '@/tabs/active'
import {totalWidth} from '@/table/columnWidths'
import {useColumnWidths} from '@/table/useColumnWidths'
import {useStocksList} from './stocksList'

const {t} = useI18n()
const dialogs = useDialogs()
// instanceId - экземпляр отчета: каждое открытие отчета - своя вкладка со своим состоянием
const props = defineProps<{instanceId: string}>()
const list = useStocksList(props.instanceId)
const {filter, rows, lotColumns} = list

// Кнопка "...": окно справочника в режиме выбора; после него варианты фильтров перечитываются, выбранная запись подставляется в фильтр
const browse = useBrowse()
const browseLocation = (): Promise<void> => browse('locations', list.loadFilters, (id) => (filter.locationId = id))
const browseGroup = (): Promise<void> => browse('itemGroups', list.loadFilters, (id) => (filter.groupId = id))
const browseAccount = (): Promise<void> => browse('accounts', list.loadFilters, (id) => (filter.accountId = id))
const browseCurrency = (): Promise<void> => browse('currencies', list.loadFilters, (id) => (filter.currencyId = id))

// Столбцы таблицы: стабильные ключи для сохранения ширин
const columns = [
  {key: 'sku', defaultWidth: 110, minWidth: 40},
  {key: 'name', defaultWidth: 240, minWidth: 40},
  {key: 'group', defaultWidth: 120, minWidth: 40},
  {key: 'type', defaultWidth: 110, minWidth: 40},
  {key: 'location', defaultWidth: 180, minWidth: 40},
  {key: 'account', defaultWidth: 220, minWidth: 40},
  {key: 'currency', defaultWidth: 90, minWidth: 40},
  {key: 'quantity', defaultWidth: 130, minWidth: 40},
  {key: 'amount', defaultWidth: 150, minWidth: 40},
  {key: 'lot_date', defaultWidth: 150, minWidth: 40},
  {key: 'document', defaultWidth: 220, minWidth: 40},
]
// Колонки партий - только у таблицы, прочитанной по партиям
const LOT_KEYS = new Set(['lot_date', 'document'])
const shownColumns = computed(() => (lotColumns.value ? columns : columns.filter((c) => !LOT_KEYS.has(c.key))))
const {colStyle, widths, resizerProps} = useColumnWidths('item_stocks', columns)
const tableStyle = computed(() => ({width: `${totalWidth(shownColumns.value, widths.value)}px`}))

// F5 работает, пока вкладка показана и поверх нет диалогов
function onWindowKeydown(e: KeyboardEvent): void {
  if (e.key !== 'F5' || dialogs.anyOpen() || e.altKey || e.ctrlKey || e.metaKey) return
  e.preventDefault()
  void list.refresh()
}

// Горячая клавиша действует, только пока вкладка показана
whileTabShown(() => window.addEventListener('keydown', onWindowKeydown), () => window.removeEventListener('keydown', onWindowKeydown))

// Вкладка сохраняется до закрытия (не пересоздается при переключении): данные загружаются один раз при создании
onMounted(() => void list.init())
</script>

<template>
  <div class="stocks">
    <div class="filter">
      <label>
        <span>{{ t('stocks.filter.location') }}</span>
        <PickerSelect v-model="filter.locationId" state-key="location" :options="list.locationOptions.value" :empty-label="t('filter.all.locations')" browsable data-test="location-filter" @browse="browseLocation"/>
      </label>
      <label class="group">
        <span>{{ t('stocks.filter.group') }}</span>
        <PickerSelect v-model="filter.groupId" state-key="item_group" :options="list.groupChoices.value" :empty-label="t('filter.all.groups')" browsable data-test="group-filter" @browse="browseGroup"/>
      </label>
      <label>
        <span>{{ t('stocks.filter.currency') }}</span>
        <PickerSelect v-model="filter.currencyId" state-key="currency" :options="list.currencyOptions.value" :empty-label="t('filter.all.currencies')" browsable data-test="currency-filter" @browse="browseCurrency"/>
      </label>
      <label class="account">
        <span>{{ t('stocks.filter.account') }}</span>
        <PickerSelect v-model="filter.accountId" state-key="account" :options="list.accountChoices.value" :empty-label="t('filter.all.accounts')" browsable data-test="account-filter" @browse="browseAccount"/>
      </label>
      <label class="search">
        <span>{{ t('stocks.filter.search') }}</span>
        <input v-model="filter.search" type="text" autocomplete="off" data-test="search" @keydown.enter.prevent="list.refresh()">
      </label>
      <label class="check">
        <input v-model="filter.hideZero" type="checkbox" data-test="hide-zero">
        <span>{{ t('stocks.filter.hide_zero') }}</span>
      </label>
      <label class="check">
        <input v-model="filter.byLots" type="checkbox" data-test="by-lots">
        <span>{{ t('stocks.filter.by_lots') }}</span>
      </label>
    </div>

    <div class="bar">
      <button type="button" class="btn" :disabled="list.loading.value" :title="hotkeyHint(t, 'toolbar.hint.refresh', 'F5')" @click="list.refresh()">{{ t('stocks.button.refresh') }}</button>
    </div>

    <div class="table-wrap" tabindex="0">
      <table :style="tableStyle">
        <colgroup>
          <col v-for="c in shownColumns" :key="c.key" :style="colStyle(c.key)">
        </colgroup>
        <thead>
        <tr>
          <th class="resizable">{{ t('stocks.column.sku') }}<span class="col-resizer" v-bind="resizerProps('sku')"/></th>
          <th class="resizable">{{ t('stocks.column.name') }}<span class="col-resizer" v-bind="resizerProps('name')"/></th>
          <th class="resizable">{{ t('stocks.column.group') }}<span class="col-resizer" v-bind="resizerProps('group')"/></th>
          <th class="resizable">{{ t('stocks.column.type') }}<span class="col-resizer" v-bind="resizerProps('type')"/></th>
          <th class="resizable">{{ t('stocks.column.location') }}<span class="col-resizer" v-bind="resizerProps('location')"/></th>
          <th class="resizable">{{ t('stocks.column.account') }}<span class="col-resizer" v-bind="resizerProps('account')"/></th>
          <th class="resizable">{{ t('stocks.column.currency') }}<span class="col-resizer" v-bind="resizerProps('currency')"/></th>
          <th class="resizable num">{{ t('stocks.column.quantity') }}<span class="col-resizer" v-bind="resizerProps('quantity')"/></th>
          <th class="resizable num">{{ t('stocks.column.amount') }}<span class="col-resizer" v-bind="resizerProps('amount')"/></th>
          <template v-if="lotColumns">
            <th class="resizable">{{ t('stocks.column.lot_date') }}<span class="col-resizer" v-bind="resizerProps('lot_date')"/></th>
            <th class="resizable">{{ t('stocks.column.document') }}<span class="col-resizer" v-bind="resizerProps('document')"/></th>
          </template>
        </tr>
        </thead>
        <tbody>
        <tr v-for="r in rows" :key="r.key">
          <td>{{ r.sku }}</td>
          <td>{{ r.name }}</td>
          <td>{{ r.group }}</td>
          <td>{{ r.type }}</td>
          <td>{{ r.location }}</td>
          <td>{{ r.account }}</td>
          <td>{{ r.currency }}</td>
          <td class="num">{{ r.quantity }}</td>
          <td class="num">{{ r.amount }}</td>
          <template v-if="lotColumns">
            <td data-test="lot-date">{{ r.lotDate }}</td>
            <td data-test="document">{{ r.document }}</td>
          </template>
        </tr>
        <tr v-if="rows.length === 0 && list.loaded.value" class="empty">
          <td :colspan="shownColumns.length">{{ t('stocks.empty') }}</td>
        </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

<style scoped>
.stocks { flex: 1; min-height: 0; display: flex; flex-direction: column; padding: 8px; gap: 8px; }
.filter { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 12px; }
.filter label { display: flex; flex-direction: column; gap: 2px; min-width: 160px; }
.filter .group { min-width: 240px; }
.filter .account { min-width: 240px; }
.filter .search { min-width: 200px; }
.filter .check { flex-direction: row; align-items: center; gap: 4px; min-width: 0; padding-bottom: 4px; }
.bar { display: flex; flex-wrap: wrap; gap: 8px; }
table { table-layout: fixed; border-collapse: collapse; }
th, td { padding: 3px 8px; text-align: left; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; border-bottom: 1px solid var(--border); }
th { position: sticky; top: 0; background: var(--chrome-bg); }
.num { text-align: right; font-variant-numeric: tabular-nums; }
tbody tr { cursor: default; }
tbody tr.empty td { color: var(--text-disabled); text-align: center; }
</style>
