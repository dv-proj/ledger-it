<script lang="ts" setup>
import CounterpartyPicker from './CounterpartyPicker.vue'
import DateField from './DateField.vue'
import FlagField from './FlagField.vue'
import {t} from './i18n'

// Общие поля любой операции (OpBase): дата, контрагент, описание и «Только рассчитать» (dry_run — показать
// проводки без сохранения). Ключ идемпотентности создаёт диалог при открытии. Блок вставляется в слот BaseDialog
// (пары подпись + поле). counterpartyLabel заменяет подпись контрагента (работодатель, магазин…).
export interface OpBaseForm {
  date: number
  counterparty_id: string
  description: string
  dry_run: boolean
}

defineProps<{ counterpartyLabel?: string, noDryRun?: boolean }>()
const form = defineModel<OpBaseForm>({required: true})
</script>

<template>
  <label>{{ t('op.date') }}</label>
  <DateField v-model="form.date"/>
  <label>{{ counterpartyLabel ?? t('op.counterparty') }}</label>
  <CounterpartyPicker v-model="form.counterparty_id" :empty-label="t('picker.none')"/>
  <label>{{ t('op.description') }}</label>
  <input v-model="form.description" autocomplete="off"/>
  <template v-if="!noDryRun">
    <span></span>
    <FlagField v-model="form.dry_run" :label="t('op.dryRun')"/>
  </template>
</template>
