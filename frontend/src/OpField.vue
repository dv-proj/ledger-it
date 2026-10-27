<script lang="ts" setup>
import {computed} from 'vue'
import {baseScale, commodities, scaleOf, warehouses} from './api/cache'
import AccountPicker from './AccountPicker.vue'
import AmountField from './AmountField.vue'
import FlagField from './FlagField.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
import {accountOf, accountScale, filteredAccounts} from './lookup'
import {counterparties} from './api/cache'
import type {Field} from './operations'
import {t} from './i18n'

// Одно поле формы операции по описанию Field (operations.ts): счёт с отбором по роли, типу и commodity,
// сумма с числом знаков по commodity счёта, справочник, флаг, текст. values — редактируемый объект (форма или
// строка таблицы), top — значения верхнего уровня формы (для строк таблицы). Значение «не задано» — пустая строка.
const props = defineProps<{ field: Field, values: Record<string, any>, top: Record<string, any>, compact?: boolean }>()

const f = props.field
const isSet = (v: unknown) => typeof v === 'string' && v !== '' && v !== '0'

// Число знаков суммы: первый подходящий источник из field.scale; по умолчанию 2.
const scale = computed(() => {
  for (const s of f.scale ?? []) {
    if (s === 'base') return baseScale()
    if ('acc' in s && isSet(props.top[s.acc])) return accountScale(props.top[s.acc])
    if ('com' in s && isSet(props.top[s.com])) return scaleOf(props.top[s.com])
    if ('rowAcc' in s && isSet(props.values[s.rowAcc])) return accountScale(props.values[s.rowAcc])
    if ('rowCom' in s && isSet(props.values[s.rowCom])) return scaleOf(props.values[s.rowCom])
  }
  return 2
})

const accountList = computed(() => {
  if (f.type !== 'account') return []
  let commodityId: string | undefined
  if (f.sameAs) {
    const id = isSet(props.values[f.sameAs]) ? props.values[f.sameAs] : props.top[f.sameAs]
    commodityId = accountOf(id)?.commodity_id
  }
  return filteredAccounts({roles: f.roles, types: f.types, commodityId})
})

const toOptions = (list: { id: string, code: string, name: string }[]): ListOption[] => list.map(c => ({value: c.id, code: c.code, title: c.name}))
const options = computed(() => toOptions((f.type === 'commodity' ? commodities.data.value : f.type === 'warehouse' ? warehouses.data.value :
    counterparties.data.value) ?? []))
</script>

<template>
  <AccountPicker v-if="field.type === 'account'" v-model="values[field.key]" :accounts="accountList" :compact="compact"
                 :none-label="field.optional ? t('picker.none') : undefined"/>
  <AmountField v-else-if="field.type === 'amount' || field.type === 'value'" v-model="values[field.key]" :scale="scale"/>
  <ListPicker v-else-if="field.type === 'commodity' || field.type === 'warehouse' || field.type === 'counterparty'"
              v-model="values[field.key]" :options="options" empty-value="" :empty-label="field.optional ? t('picker.none') : undefined"
              :placeholder="field.optional ? t('picker.none') : t('picker.choose')"/>
  <FlagField v-else-if="field.type === 'flag'" v-model="values[field.key]"/>
  <input v-else v-model="values[field.key]" autocomplete="off"/>
</template>
