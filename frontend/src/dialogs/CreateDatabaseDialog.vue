<script setup lang="ts">
import {onMounted, useId} from 'vue'
import FormField from '@/components/FormField.vue'
import {languages} from '@/i18n'
import BaseDialog from './BaseDialog.vue'
import {DENOMS, useCreateDatabaseForm} from './createDatabaseForm'

const emit = defineEmits<{ close: [] }>()

const form = useCreateDatabaseForm()
const {language, title, code, symbol, name, denom, separator, testData, currencies, busy, errors, generalError, tr} = form
const formId = useId()
const listId = useId()

onMounted(form.loadCurrencies)

async function onSubmit() {
  if (await form.submit()) emit('close')
}
</script>

<template>
  <BaseDialog :title="tr('dialog.create_db.title')" @close="emit('close')">
    <form :id="formId" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('dialog.create_db.field.title')" :error="errors.title">
        <input :id="f.id" v-model="title" type="text" :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('dialog.create_db.field.language')" :error="errors.language">
        <select :id="f.id" v-model="language">
          <option v-for="lang in languages" :key="lang" :value="lang">{{ lang.toUpperCase() }}</option>
        </select>
      </FormField>
      <fieldset>
        <legend>{{ tr('dialog.create_db.currency') }}</legend>
        <FormField v-slot="f" :label="tr('dialog.create_db.field.currency_code')" :error="errors.code">
          <input :id="f.id" v-model="code" type="text" :list="listId" maxlength="10" autocomplete="off"
                 :aria-invalid="f.invalid" :aria-describedby="f.describedBy">
          <datalist :id="listId">
            <option v-for="c in currencies" :key="c.id" :value="c.id">{{ c.name }}</option>
          </datalist>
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
      <FormField v-slot="f" :label="tr('dialog.create_db.field.separator')" :error="errors.separator">
        <input :id="f.id" v-model="separator" type="text" maxlength="2" :aria-invalid="f.invalid"
               :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('dialog.create_db.field.test_data')" :hint="tr('dialog.create_db.test_data_hint')">
        <input :id="f.id" v-model="testData" type="checkbox" :aria-describedby="f.describedBy">
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy">{{ tr('dialog.ok') }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
fieldset { margin: 8px 0; padding: 4px 10px 6px; border: 1px solid var(--border); }
legend { padding: 0 4px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
