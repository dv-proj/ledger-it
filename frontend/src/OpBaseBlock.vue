<script lang="ts" setup>
import {computed} from 'vue'
import {counterparties} from './api/cache'
import DateField from './DateField.vue'
import FlagField from './FlagField.vue'
import ListPicker, {ListOption} from './ListPicker.vue'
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

const options = computed((): ListOption[] => (counterparties.data.value ?? []).map(c => ({value: c.id, code: c.code, title: c.name})))
</script>

<template>
  <label>{{ t('op.date') }}</label>
  <DateField v-model="form.date"/>
  <label>{{ counterpartyLabel ?? t('op.counterparty') }}</label>
  <ListPicker v-model="form.counterparty_id" :options="options" empty-value="0" :empty-label="t('picker.none')"
              :placeholder="t('picker.none')"/>
  <label>{{ t('op.description') }}</label>
  <input v-model="form.description" autocomplete="off"/>
  <template v-if="!noDryRun">
    <span></span>
    <FlagField v-model="form.dry_run" :label="t('op.dryRun')"/>
  </template>
</template>
