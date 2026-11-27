<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import {computed, onMounted, useId} from 'vue'
import type {Item} from '@/api/gen/item'
import type {ItemGroup} from '@/api/gen/itemgroup'
import {useBrowse} from '@/catalog/browse'
import FormField from '@/components/FormField.vue'
import PickerSelect from '@/components/PickerSelect.vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useItemForm} from './itemForm'

// Редактор номенклатуры: создание (item не задана) или изменение
const props = defineProps<{
  item?: Item
  groups: readonly ItemGroup[]
  // Группа новой номенклатуры
  groupId?: string
  // Перечитать список групп (после работы с окном справочника групп)
  reloadGroups?: () => Promise<void>
}>()
const emit = defineEmits<{ close: []; saved: [id: string] }>()

const form = useItemForm(props, () => props.groups)
const {group, sku, name, type, unit, groupChoices, typeOptions, unitOptions, busy, errors, generalError, tr} = form
const formId = useId()

// Кнопка "...": окно справочника в режиме выбора; после него список перечитывается, выбранная запись подставляется в поле
const browse = useBrowse()
const browseGroup = (): Promise<void> => browse('itemGroups', async () => void (await props.reloadGroups?.()), (id) => (group.value = id))
const browseUnit = (): Promise<void> => browse('units', form.reloadUnits, (id) => (unit.value = id))

onMounted(() => void form.loadRefs())

const saveLabel = computed(() => tr('dialog.save'))
const saveHint = computed(() => hotkeyHint(tr, 'dialog.hint.save', 'Ctrl+Enter'))

async function onSubmit() {
  if (busy.value) return
  const saved = await form.submit()
  if (saved) emit('saved', saved)
}
</script>

<template>
  <BaseDialog :title="item ? tr('dialog.item_edit.title_edit') : tr('dialog.item_edit.title_new')" resizable bounds-key="item_edit"
              submit-on-ctrl-enter @close="emit('close')" @submit="onSubmit">
    <form :id="formId" class="item-form" novalidate @submit.prevent="onSubmit">
      <FormField v-slot="f" :label="tr('items.field.group')" :error="errors.group">
        <PickerSelect :id="f.id" v-model="group" state-key="item_group" :options="groupChoices" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="group" @browse="browseGroup"/>
      </FormField>
      <FormField v-slot="f" :label="tr('items.field.sku')" :error="errors.sku">
        <input :id="f.id" v-model="sku" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('items.field.name')" :error="errors.name">
        <input :id="f.id" v-model="name" type="text" autocomplete="off" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
      </FormField>
      <FormField v-slot="f" :label="tr('items.field.type')" :error="errors.type">
        <select :id="f.id" v-model="type" :aria-invalid="f.invalid || undefined" :aria-describedby="f.describedBy">
          <option v-for="o in typeOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
        </select>
      </FormField>
      <FormField v-slot="f" :label="tr('items.field.unit')" :error="errors.unit">
        <PickerSelect :id="f.id" v-model="unit" state-key="unit" :options="unitOptions" browsable :invalid="f.invalid" :described-by="f.describedBy" data-test="unit" @browse="browseUnit"/>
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
.item-form { min-width: 500px; }
.general-error { margin: 6px 0; color: var(--danger); }
</style>
