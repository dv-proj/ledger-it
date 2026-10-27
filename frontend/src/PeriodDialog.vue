<script lang="ts" setup>
import {ref} from 'vue'
import {errorText, periodApi} from './api'
import BaseDialog from './BaseDialog.vue'
import DateField from './DateField.vue'
import {t} from './i18n'

// Создание периода (Period.Create) или серии периодов (Period.Generate: единица длины, шаг и число периодов).
// Стыковку с предыдущим периодом проверяет API.
const props = defineProps<{ mode: 'create' | 'generate' }>()
const emit = defineEmits<{ close: [], saved: [] }>()

const from = ref(0)
const to = ref(0)
const note = ref('')
const unit = ref('month')
const step = ref('1')
const count = ref('12')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    if (props.mode === 'create') await periodApi.create({date_from: from.value, date_to: to.value, note: note.value})
    else await periodApi.generate({start: from.value, unit: unit.value, step: Number(step.value), count: Number(count.value)})
    emit('saved')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog :name="'period-' + mode" icon="periods" :title="t('period.' + mode)" :busy="busy" :error="error" @ok="submit"
              @cancel="emit('close')">
    <label for="pd-from">{{ t(mode === 'create' ? 'period.from' : 'period.start') }}</label>
    <DateField id="pd-from" v-model="from"/>
    <template v-if="mode === 'create'">
      <label for="pd-to">{{ t('period.to') }}</label>
      <DateField id="pd-to" v-model="to"/>
      <label for="pd-note">{{ t('account.note') }}</label>
      <input id="pd-note" v-model="note" autocomplete="off"/>
    </template>
    <template v-else>
      <label for="pd-unit">{{ t('period.unit') }}</label>
      <select id="pd-unit" v-model="unit">
        <option value="day">{{ t('period.unit.day') }}</option>
        <option value="week">{{ t('period.unit.week') }}</option>
        <option value="month">{{ t('period.unit.month') }}</option>
      </select>
      <label for="pd-step">{{ t('period.step') }}</label>
      <input id="pd-step" v-model="step" inputmode="numeric" autocomplete="off"/>
      <label for="pd-count">{{ t('period.count') }}</label>
      <input id="pd-count" v-model="count" inputmode="numeric" autocomplete="off"/>
    </template>
  </BaseDialog>
</template>
