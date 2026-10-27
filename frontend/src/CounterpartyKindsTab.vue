<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {dictionaryApi, errorText, KindItem} from './api'
import ConfirmDialog from './ConfirmDialog.vue'
import CounterpartyKindDialog from './CounterpartyKindDialog.vue'
import Icon from './Icon.vue'
import {t} from './i18n'

// Вкладка справочника «Виды контрагентов»: список (Dictionary.ListKinds, по алфавиту), создание, переименование и
// удаление (Dictionary.*CounterpartyKind). Вид — одно значение; используемый контрагентами вид удалить нельзя.
// Список запрашивается у API при каждом открытии, обновлении и после изменения (каждый вызов виден в «Истории команд»).
const props = defineProps<{ revision: number }>()

const items = ref<KindItem[]>([])
const error = ref('')
const loaded = ref(false)
const selectedKind = ref('')
const dialog = ref<'' | 'create' | 'edit' | 'delete'>('')

async function load() {
  error.value = ''
  try {
    items.value = (await dictionaryApi.listKinds({table: 'counterparty_kinds'})).items
    if (!items.value.some(k => k.code === selectedKind.value)) selectedKind.value = ''
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => props.revision, load)

const selected = computed(() => items.value.find(k => k.code === selectedKind.value))
const remove = async () => { await dictionaryApi.deleteCounterpartyKind({kind: selectedKind.value}) }

function saved(_: unknown, kind: string) {
  dialog.value = ''
  selectedKind.value = kind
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
      <button @click="dialog = 'create'"><Icon name="plus"/>{{ t('action.create') }}</button>
      <button :disabled="!selected" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button :disabled="!selected" @click="dialog = 'delete'"><Icon name="trash"/>{{ t('action.delete') }}</button>
      <button @click="load">{{ t('toolbar.refresh') }}</button>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'counterparty-kinds'">
        <thead>
        <tr>
          <th data-col="kind">{{ t('dict.kind') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="k in items" :key="k.code" :class="{selected: k.code === selectedKind}" @click="selectedKind = k.code"
            @dblclick="selectedKind = k.code; dialog = 'edit'">
          <td>{{ k.name }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <CounterpartyKindDialog v-if="dialog === 'create'" @close="dialog = ''" @saved="saved"/>
    <CounterpartyKindDialog v-if="dialog === 'edit' && selected" :kind="selected.code" @close="dialog = ''" @saved="saved"/>
    <ConfirmDialog v-if="dialog === 'delete' && selected" :title="t('action.delete')" :action="remove"
                   :message="t('counterpartyKind.deleteConfirm', {name: selected.name})" @close="dialog = ''" @done="removed"/>
  </div>
</template>
