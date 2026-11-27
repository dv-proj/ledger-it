<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import ComboBox from '@/components/ComboBox.vue'
import FormatFields from '@/components/FormatFields.vue'
import FormField from '@/components/FormField.vue'
import {languages} from '@/i18n'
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
const currencyOptions = computed(() => currencies.value.map((c) => ({value: c.id, label: c.name})))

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
            <option v-for="lang in languages" :key="lang" :value="lang">{{ lang.toUpperCase() }}</option>
          </select>
        </FormField>
        <FormField v-slot="f" :label="tr('settings.field.default_currency')" :error="errors.defaultCurrency">
          <ComboBox :id="f.id" v-model="defaultCurrency" :options="currencyOptions" :maxlength="10" :invalid="f.invalid"
                    :described-by="f.describedBy"/>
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
