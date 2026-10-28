<script lang="ts" setup>
import {onMounted, ref} from 'vue'
import {Language} from '../wailsjs/go/desktop/App'
import {errorText, systemApi} from './api'
import BaseDialog from './BaseDialog.vue'
import FlagField from './FlagField.vue'
import FormatField from './FormatField.vue'
import LanguageSelect from './LanguageSelect.vue'
import {defaultDateFormat, defaultTimeFormat} from './datefmt'
import {t} from './i18n'

// Однократная инициализация новой БД (System.Init): базовая валюта, разделитель кодов счетов, форматы даты и времени,
// план счетов по умолчанию. Введённое отправляется как есть; все проверки делает API.
const emit = defineEmits<{ close: [], done: [] }>()

const code = ref(t('init.defaultCode'))
const name = ref(t('init.defaultName'))
const unit = ref(t('init.defaultUnit'))
const scale = ref('2')
const separator = ref(':')
const dateFormat = ref(defaultDateFormat)
const timeFormat = ref(defaultTimeFormat)
const chart = ref(true)
const error = ref('')
const busy = ref(false)
const language = ref('')

onMounted(async () => {
  language.value = await Language()
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await systemApi.init({
      base_code: code.value, base_name: name.value, base_unit: unit.value, base_scale: Number(scale.value),
      account_separator: separator.value, create_default_chart: chart.value, language: language.value,
      date_format: dateFormat.value, time_format: timeFormat.value,
    })
    emit('done')
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="init" :title="t('init.title')" :busy="busy" :error="error" :ok-label="t('init.ok')" @ok="submit"
              @cancel="emit('close')">
    <p class="hint">{{ t('init.hint') }}</p>
    <LanguageSelect class="hint"/>
    <label for="init-code">{{ t('init.code') }}</label>
    <input id="init-code" v-model="code" autocomplete="off"/>
    <label for="init-name">{{ t('init.name') }}</label>
    <input id="init-name" v-model="name" autocomplete="off"/>
    <label for="init-unit">{{ t('init.unit') }}</label>
    <input id="init-unit" v-model="unit" autocomplete="off"/>
    <label for="init-scale">{{ t('init.scale') }}</label>
    <input id="init-scale" v-model="scale" inputmode="numeric" autocomplete="off"/>
    <label for="init-sep">{{ t('init.separator') }}</label>
    <input id="init-sep" v-model="separator" autocomplete="off"/>
    <label for="init-datefmt">{{ t('init.dateFormat') }}</label>
    <FormatField id="init-datefmt" v-model="dateFormat" kind="date"/>
    <label for="init-timefmt">{{ t('init.timeFormat') }}</label>
    <FormatField id="init-timefmt" v-model="timeFormat" kind="time"/>
    <span></span>
    <FlagField v-model="chart" :label="t('init.chart')"/>
  </BaseDialog>
</template>

<style scoped>
.hint {
  grid-column: 1 / -1;
  margin: 0;
  color: var(--muted);
}
</style>
