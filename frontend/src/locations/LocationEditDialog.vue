<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Location} from '@/api/gen/location'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {limitLocationCode, useLocationForm} from './locationForm'

// Редактор места хранения: создание (location не задано) или изменение
const props = defineProps<{ location?: Location }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useLocationForm(props.location)
const {code, name, account, accountChoices, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника счетов в режиме выбора; после него список перечитывается
const browse = useBrowse()
const browseAccount = (): Promise<void> => browse('accounts', form.reloadAccounts, (id) => (account.value = id))

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

// Ограничение ввода кода: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onCodeInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitLocationCode(input.value)
  if (limited !== input.value) input.value = limited
  code.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="location ? tr('dialog.location_edit.title_edit') : tr('dialog.location_edit.title_new')" resizable bounds-key="location_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="location-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('locations.field.code')" :error="errors.code">
        <input :id="f.id" :value="code" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onCodeInput">
      </FormField>
      <FormField v-slot="f" :label="tr('locations.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('locations.field.account')" :tooltip="tr('locations.tip.account')" :error="errors.account">
        <PickerSelect :id="f.id" v-model="account" state-key="account" :options="accountChoices" :empty-label="tr('picker.not_set')" browsable :invalid="f.invalid"
                      :described-by="f.describedBy" data-test="account" @browse="browseAccount"/>
      </FormField>
      <p v-if="generalError" class="general-error" role="alert">{{ generalError }}</p>
    </form>
    <template #footer>
      <button type="submit" class="btn" :form="formId" :disabled="busy" :title="saveHint">{{ saveLabel }}</button>
      <button type="button" class="btn" :title="hotkeyHint(tr, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ tr('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.location-form { min-width: 420px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
