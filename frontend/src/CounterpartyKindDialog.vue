<script lang="ts" setup>
import {ref} from 'vue'
import {CounterpartyKind, dictionaryApi, errorText} from './api'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Создание и переименование вида контрагента: Dictionary.CreateCounterpartyKind / UpdateCounterpartyKind.
// item — переименовываемый вид (без него создаётся новый). saved передаёт id вида.
const props = defineProps<{ item?: CounterpartyKind }>()
const emit = defineEmits<{ close: [], saved: [regenerated: never[], id: string] }>()

const name = ref(props.item?.name ?? '')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const k = props.item
        ? await dictionaryApi.updateCounterpartyKind({id: props.item.id, name: name.value})
        : await dictionaryApi.createCounterpartyKind({name: name.value})
    emit('saved', [], k.id)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="dict-counterparty-kind" icon="counterpartyKinds" :title="t(`counterpartyKind.${item ? 'edit' : 'create'}`)"
              :busy="busy" :error="error" @ok="submit" @cancel="emit('close')">
    <label for="k-name">{{ t('dict.name') }}</label>
    <input id="k-name" v-model="name" autocomplete="off"/>
  </BaseDialog>
</template>
