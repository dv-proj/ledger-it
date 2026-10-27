<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {dictionaryApi, errorText} from './api'
import {kinds} from './api/cache'
import ConfirmDialog from './ConfirmDialog.vue'
import CounterpartyKindDialog from './CounterpartyKindDialog.vue'
import Icon from './Icon.vue'
import {t} from './i18n'

// Вкладка справочника «Виды контрагентов»: список (Dictionary.ListKinds, по алфавиту наименования),
// создание, изменение наименования и удаление (Dictionary.*CounterpartyKind). Используемый вид удалить нельзя.
defineProps<{ revision: number }>()

const cache = kinds('counterparty_kinds')
const error = ref('')
const loaded = ref(false)
const selectedCode = ref('')
const dialog = ref<'' | 'create' | 'edit' | 'delete'>('')

async function load() {
  error.value = ''
  try {
    await cache.get()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(cache.data, list => {
  if (!list?.some(k => k.code === selectedCode.value)) selectedCode.value = ''
})

const selected = computed(() => cache.data.value?.find(k => k.code === selectedCode.value))
const remove = async () => { await dictionaryApi.deleteCounterpartyKind({code: selectedCode.value}) }

function saved(_: unknown, code: string) {
  dialog.value = ''
  selectedCode.value = code
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button @click="dialog = 'create'"><Icon name="plus"/>{{ t('action.create') }}</button>
      <button :disabled="!selected" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button :disabled="!selected" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <button @click="load">{{ t('toolbar.refresh') }}</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="cache.data.value?.length" v-col-widths="'counterparty-kinds'">
        <thead>
        <tr>
          <th data-col="code">{{ t('dict.code') }}</th>
          <th data-col="name">{{ t('dict.name') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="k in cache.data.value" :key="k.code" :class="{selected: k.code === selectedCode}" @click="selectedCode = k.code"
            @dblclick="selectedCode = k.code; dialog = 'edit'">
          <td>{{ k.code }}</td>
          <td>{{ k.name }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <CounterpartyKindDialog v-if="dialog === 'create'" @close="dialog = ''" @saved="saved"/>
    <CounterpartyKindDialog v-if="dialog === 'edit' && selected" :item="selected" @close="dialog = ''" @saved="saved"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('counterpartyKind.deleteConfirm', {name: selected.name})" @close="dialog = ''" @done="dialog = ''"/>
  </div>
</template>
