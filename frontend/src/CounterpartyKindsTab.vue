<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {CounterpartyKind, dictionaryApi, errorText} from './api'
import ConfirmDialog from './ConfirmDialog.vue'
import CounterpartyKindDialog from './CounterpartyKindDialog.vue'
import Icon from './Icon.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'

// Вкладка справочника «Виды контрагентов»: список (Dictionary.ListCounterpartyKinds, по алфавиту), создание, переименование и
// удаление (Dictionary.*CounterpartyKind). используемый контрагентами вид удалить нельзя.
// Список запрашивается у API при каждом открытии, обновлении и после изменения (каждый вызов виден в «Истории команд»).
const props = defineProps<{ revision: number }>()

const items = ref<CounterpartyKind[]>([])
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const dialog = ref<'' | 'create' | 'edit' | 'delete'>('')

async function load() {
  error.value = ''
  try {
    items.value = (await dictionaryApi.listCounterpartyKinds()).items
    if (!items.value.some(k => k.id === selectedId.value)) selectedId.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, load)

const selected = computed(() => items.value.find(k => k.id === selectedId.value))
const remove = async () => { await dictionaryApi.deleteCounterpartyKind({id: selectedId.value}) }

useHotkeys({
  Insert: () => { dialog.value = 'create' },
  F2: () => { if (selected.value) dialog.value = 'edit' },
  Enter: () => { if (selected.value) dialog.value = 'edit' },
  Delete: () => { if (selected.value) dialog.value = 'delete' },
  F5: load,
})

function saved(_: unknown, id: string) {
  dialog.value = ''
  selectedId.value = id
  void load()
}

function removed() {
  dialog.value = ''
  void load()
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'create'"><Icon name="plus"/>{{ t('action.create') }}</button>
      <button :disabled="!selected" title="F2" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button :disabled="!selected" title="Delete" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'counterparty-kinds'">
        <thead>
        <tr>
          <th data-col="name">{{ t('dict.name') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="k in items" :key="k.id" :class="{selected: k.id === selectedId}" @click="selectedId = k.id"
            @dblclick="selectedId = k.id; dialog = 'edit'">
          <td>{{ k.name }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <CounterpartyKindDialog v-if="dialog === 'create'" @close="dialog = ''" @saved="saved"/>
    <CounterpartyKindDialog v-if="dialog === 'edit' && selected" :item="selected" @close="dialog = ''" @saved="saved"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('counterpartyKind.deleteConfirm', {name: selected.name})" @close="dialog = ''" @done="removed"/>
  </div>
</template>
