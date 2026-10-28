<script lang="ts" setup>
import {computed, onMounted, ref, watch} from 'vue'
import {Commodity, Counterparty, dictionaryApi, errorText, RegeneratedAccount, Warehouse} from './api'
import {counterpartyKindName, counterpartyKinds, kindName, kinds} from './api/cache'
import DictDialog, {DictKind} from './DictDialog.vue'
import FlagField from './FlagField.vue'
import Icon from './Icon.vue'
import RegeneratedDialog from './RegeneratedDialog.vue'
import {t} from './i18n'
import {useHotkeys} from './hotkeys'

// Вкладка справочника «Товары и валюты» / «Склады» / «Контрагенты» (kind): список по фильтру (Dictionary.List*)
// и диалоги создания и изменения. Удаления нет — только деактивация (в диалоге изменения).
type Item = Commodity | Warehouse | Counterparty
const props = defineProps<{ kind: DictKind, revision: number }>()

const items = ref<Item[]>([])
const query = ref('')
const activeOnly = ref(false)
const error = ref('')
const loaded = ref(false)
const selectedId = ref('')
const dialog = ref<'' | 'create' | 'edit'>('')
const regenerated = ref<RegeneratedAccount[]>([])

const kindTable = 'commodity_kinds'
const hasKind = computed(() => props.kind !== 'warehouse')

async function load() {
  error.value = ''
  try {
    if (props.kind === 'commodity') await kinds(kindTable).get()
    else if (props.kind === 'counterparty') await counterpartyKinds.get()
    const q = {query: query.value, active_only: activeOnly.value}
    if (props.kind === 'commodity') items.value = (await dictionaryApi.listCommodities({...q, kind: ''})).items
    else if (props.kind === 'warehouse') items.value = (await dictionaryApi.listWarehouses(q)).items
    else items.value = (await dictionaryApi.listCounterparties({...q, kind_id: '0'})).items
  } catch (e) {
    error.value = errorText(e)
  } finally {
    loaded.value = true
  }
}

onMounted(load)
watch(() => [props.revision, props.kind, activeOnly.value], load)

const selected = computed(() => items.value.find(i => i.id === selectedId.value))
const row = (i: Item) => i as Commodity & Counterparty

useHotkeys({
  Insert: () => { dialog.value = 'create' },
  F2: () => { if (selected.value) dialog.value = 'edit' },
  Enter: () => { if (selected.value) dialog.value = 'edit' },
  F5: load,
})

function saved(list: RegeneratedAccount[]) {
  dialog.value = ''
  regenerated.value = list
  void load()
}
</script>

<template>
  <div class="rt">
    <div class="toolbar">
      <button title="Insert" @click="dialog = 'create'"><Icon name="plus"/>{{ t('action.create') }}</button>
      <button :disabled="!selected" title="F2" @click="dialog = 'edit'"><Icon name="edit"/>{{ t('action.edit') }}</button>
      <button title="F5" @click="load">{{ t('toolbar.refresh') }}</button>
      <span class="sep"></span>
      <input v-model="query" class="search" :placeholder="t('dict.search')" @keydown.enter.prevent="load"/>
      <FlagField v-model="activeOnly" :label="t('dict.activeOnly')"/>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap" tabindex="0">
      <table v-if="items.length" v-col-widths="'dict-' + kind">
        <thead>
        <tr>
          <th data-col="code">{{ t('dict.code') }}</th>
          <th data-col="name">{{ t('dict.name') }}</th>
          <th v-if="hasKind" data-col="kind">{{ t('dict.kind') }}</th>
          <template v-if="kind === 'commodity'">
            <th data-col="unit">{{ t('commodity.unit') }}</th>
            <th data-col="scale" class="num">{{ t('commodity.scale') }}</th>
          </template>
          <th data-col="active">{{ t('dict.active') }}</th>
          <th data-col="note">{{ t('dict.note') }}</th>
        </tr>
        </thead>
        <tbody>
        <tr v-for="i in items" :key="i.id" :class="{selected: i.id === selectedId}" @click="selectedId = i.id"
            @dblclick="selectedId = i.id; dialog = 'edit'">
          <td>{{ i.code }}</td>
          <td>{{ i.name }}</td>
          <td v-if="hasKind" class="muted">{{ kind === 'commodity' ? kindName(kindTable, row(i).kind) : counterpartyKindName(row(i).kind_id) }}</td>
          <template v-if="kind === 'commodity'">
            <td>{{ row(i).unit }}</td>
            <td class="num">{{ row(i).scale }}</td>
          </template>
          <td>{{ i.is_active ? t('dialog.yes') : t('dialog.no') }}</td>
          <td class="muted">{{ i.note }}</td>
        </tr>
        </tbody>
      </table>
      <p v-else-if="loaded" class="empty">{{ t('dict.empty') }}</p>
    </div>

    <DictDialog v-if="dialog === 'create'" :kind="kind" @close="dialog = ''" @saved="saved"/>
    <DictDialog v-if="dialog === 'edit' && selected" :kind="kind" :item="selected" @close="dialog = ''" @saved="saved"/>
    <RegeneratedDialog v-if="regenerated.length" :items="regenerated" @close="regenerated = []"/>
  </div>
</template>

<style scoped>
.search {
  width: 14rem;
  padding: 0.2rem 0.5rem;
}
</style>
