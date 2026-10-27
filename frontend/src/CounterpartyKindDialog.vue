<script lang="ts" setup>
import {ref} from 'vue'
import {dictionaryApi, errorText} from './api'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Создание и переименование вида контрагента: Dictionary.CreateCounterpartyKind / UpdateCounterpartyKind.
// Вид — одно значение (оно же ключ); kind — переименовываемый вид (без него создаётся новый). saved передаёт значение вида.
const props = defineProps<{ kind?: string }>()
const emit = defineEmits<{ close: [], saved: [regenerated: never[], kind: string] }>()

const value = ref(props.kind ?? '')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const k = props.kind === undefined
        ? await dictionaryApi.createCounterpartyKind({kind: value.value})
        : await dictionaryApi.updateCounterpartyKind({kind: props.kind, new_kind: value.value})
    emit('saved', [], k.kind)
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <BaseDialog name="dict-counterparty-kind" icon="counterpartyKinds" :title="t(`counterpartyKind.${kind === undefined ? 'create' : 'edit'}`)"
              :busy="busy" :error="error" @ok="submit" @cancel="emit('close')">
    <label for="k-kind">{{ t('dict.kind') }}</label>
    <input id="k-kind" v-model="value" autocomplete="off"/>
  </BaseDialog>
</template>
