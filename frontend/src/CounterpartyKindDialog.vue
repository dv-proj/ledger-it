<script lang="ts" setup>
import {ref} from 'vue'
import {dictionaryApi, errorText, KindItem} from './api'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Создание и изменение вида контрагента: Dictionary.CreateCounterpartyKind / UpdateCounterpartyKind.
// item — изменяемый вид (без него создаётся новый); код при изменении неизменяем. saved передаёт код вида.
const props = defineProps<{ item?: KindItem }>()
const emit = defineEmits<{ close: [], saved: [regenerated: never[], code: string] }>()

const code = ref(props.item?.code ?? '')
const name = ref(props.item?.name ?? '')
const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const k = props.item
        ? await dictionaryApi.updateCounterpartyKind({code: code.value, name: name.value})
        : await dictionaryApi.createCounterpartyKind({code: code.value, name: name.value})
    emit('saved', [], k.code)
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
    <label for="k-code">{{ t('dict.code') }}</label>
    <input id="k-code" v-model="code" :disabled="!!item" autocomplete="off"/>
    <label for="k-name">{{ t('dict.name') }}</label>
    <input id="k-name" v-model="name" autocomplete="off"/>
  </BaseDialog>
</template>
