<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, useId} from 'vue'
import type {Unit} from '@/api/gen/unit'
import FormField from '@/components/FormField.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {limitUnitDenom, UNIT_DENOM_MAX_LENGTH, useUnitForm} from './unitForm'

// Редактор единицы измерения: создание (unit не задана) или изменение; у используемой единицы код и точность закрыты
const props = defineProps<{ unit?: Unit }>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useUnitForm(props.unit)
const {code, name, denom, locked, busy, errors, generalError, tr} = form
const formId = useId()

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))
const lockedHint = computed(() => (locked.value ? tr('units.hint.locked') : undefined))

// Ограничение ввода точности: значение в поле правится явно, модель может остаться прежней и Vue не перерисует поле
function onDenomInput(e: Event): void {
  const input = e.target as HTMLInputElement
  const limited = limitUnitDenom(input.value)
  if (limited !== input.value) input.value = limited
  denom.value = limited
}

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="unit ? tr('dialog.unit_edit.title_edit') : tr('dialog.unit_edit.title_new')" resizable bounds-key="unit_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="unit-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('units.field.code')" :error="errors.code" :hint="lockedHint">
        <input :id="f.id" v-model="code" type="text" autocomplete="off" :disabled="locked" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('units.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('units.field.denom')" :error="errors.denom" :hint="tr('units.hint.denom')">
        <input :id="f.id" :value="denom" type="text" inputmode="numeric" autocomplete="off" :maxlength="UNIT_DENOM_MAX_LENGTH" :disabled="locked"
               :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy" @input="onDenomInput">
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
.unit-form { min-width: 460px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
