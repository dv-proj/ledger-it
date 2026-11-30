<script setup lang="ts">
import {currencyOption} from '@/format/refs'
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import FormatFields from '@/components/FormatFields.vue'
import FormField from '@/components/FormField.vue'
import PickerSelect, {type PickerOption} from '@/components/PickerSelect.vue'
import {useBrowse} from '@/catalog/browse'
import {languageName, languages} from '@/i18n'
import BaseDialog from './BaseDialog.vue'
import {useSettingsForm} from './settingsForm'

const emit = defineEmits<{ close: [] }>()

const form = useSettingsForm()
const {
  title, language, defaultCurrency, codeSeparator, dateFormat, timeFormat, decimalSeparator,
  createdAt, currencies, loaded, busy, errors, generalError, tr,
} = form
const formId = useId()
const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
// Язык БД, для которого нет локали (внешний файл не найден), показывается как есть
const languageOptions = computed(() => (languages.includes(language.value) ? languages : [language.value, ...languages]))
const currencyOptions = computed<PickerOption[]>(() => currencies.value.map(currencyOption))

// Кнопка "...": окно валют в режиме выбора; после него список перечитывается, выбранная валюта подставляется в поле
const browse = useBrowse()
const browseCurrency = (): Promise<void> => browse('currencies', form.loadCurrencies, (id) => (defaultCurrency.value = id))

onMounted(async () => {
  if (!(await form.load())) emit('close')
})

async function onSubmit() {
  if (busy.value || !loaded.value) return
  if (await form.submit()) emit('close')
}
</script>

<template>
  <BaseDialog :title="tr('dialog.settings.title')" resizable bounds-key="settings" submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" novalidate @submit.prevent="onSubmit">
      <template v-if="loaded">
        <FormField v-slot="f" :label="tr('settings.field.created_at')">
          <input :id="f.id" :value="createdAt" type="text" readonly>
        </FormField>
        <FormField v-slot="f" :label="tr('settings.field.title')" :error="errors.title">
          <input :id="f.id" v-model="title" type="text" :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
        </FormField>
        <FormField v-slot="f" :label="tr('settings.field.language')" :error="errors.language">
          <select :id="f.id" v-model="language">
            <option v-for="lang in languageOptions" :key="lang" :value="lang">{{ languages.includes(lang) ? languageName(lang) : lang }}</option>
          </select>
        </FormField>
        <FormField v-slot="f" :label="tr('settings.field.default_currency')" :error="errors.defaultCurrency">
          <PickerSelect :id="f.id" v-model="defaultCurrency" state-key="currency" :options="currencyOptions" browsable :invalid="f.invalid"
                        :described-by="f.describedBy" data-test="default-currency" @browse="browseCurrency"/>
        </FormField>
        <FormatFields v-model:code-separator="codeSeparator" v-model:date-format="dateFormat"
                      v-model:time-format="timeFormat" v-model:decimal-separator="decimalSeparator"
                      :tr="tr" :errors="errors"/>
        <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
      </template>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy || !loaded" :title="saveHint">{{ saveLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.general-error { margin: 6px 0; color: var(--danger); }
input[readonly] { color: var(--text-disabled); }
</style>
