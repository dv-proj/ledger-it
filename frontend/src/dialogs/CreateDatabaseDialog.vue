<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import ComboBox from '@/components/ComboBox.vue'
import FormatFields from '@/components/FormatFields.vue'
import FormField from '@/components/FormField.vue'
import {languageName, languages} from '@/i18n'
import BaseDialog from './BaseDialog.vue'
import {DENOMS, useCreateDatabaseForm} from './createDatabaseForm'

const emit = defineEmits<{ close: [] }>()

const form = useCreateDatabaseForm()
const {
  language, title, code, symbol, name, denom, testData, codeSeparator, dateFormat, timeFormat, decimalSeparator,
  currencies, busy, errors, generalError, tr,
} = form
const formId = useId()
const okLabel = computed(() => tr('dialog.ok'))
const okHint = computed(() => hotkeyHint(tr, 'dialog.hint.ok', 'Ctrl+Enter'))
const currencyOptions = computed(() => currencies.value.map((c) => ({value: c.id, label: c.name})))

onMounted(form.loadCurrencies)

async function onSubmit() {
  if (busy.value) return
  if (await form.submit()) emit('close')
}
</script>

<template>
  <BaseDialog :title="tr('dialog.create_db.title')" submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('dialog.create_db.field.title')" :error="errors.title">
        <input :id="f.id" v-model="title" type="text" :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('dialog.create_db.field.language')" :error="errors.language">
        <select :id="f.id" v-model="language">
          <option v-for="lang in languages" :key="lang" :value="lang">{{ languageName(lang) }}</option>
        </select>
      </FormField>
      <fieldset>
        <legend>{{ tr('dialog.create_db.currency') }}</legend>
        <FormField v-slot="f" :label="tr('dialog.create_db.field.currency_code')" :error="errors.code">
          <ComboBox :id="f.id" v-model="code" :options="currencyOptions" :maxlength="10" :invalid="f.invalid"
                    :described-by="f.describedBy"/>
        </FormField>
        <FormField v-slot="f" :label="tr('dialog.create_db.field.currency_symbol')" :error="errors.symbol">
          <input :id="f.id" v-model="symbol" type="text" :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
        </FormField>
        <FormField v-slot="f" :label="tr('dialog.create_db.field.currency_name')" :error="errors.name">
          <input :id="f.id" v-model="name" type="text" :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
        </FormField>
        <FormField v-slot="f" :label="tr('dialog.create_db.field.precision')" :error="errors.denom">
          <select :id="f.id" v-model.number="denom">
            <option v-for="d in DENOMS" :key="d" :value="d">{{ d }}</option>
          </select>
        </FormField>
      </fieldset>
      <FormatFields v-model:code-separator="codeSeparator" v-model:date-format="dateFormat"
                    v-model:time-format="timeFormat" v-model:decimal-separator="decimalSeparator"
                    :tr="tr" :errors="errors"/>
      <FormField v-slot="f" :label="tr('dialog.create_db.field.test_data')" :hint="tr('dialog.create_db.test_data_hint')">
        <input :id="f.id" v-model="testData" type="checkbox" :aria-describedby="f.describedBy">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="okHint">{{ okLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
fieldset { margin: 8px 0; padding: 4px 10px 6px; border: 1px solid var(--border); }
legend { padding: 0 4px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
