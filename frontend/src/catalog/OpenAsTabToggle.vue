<script setup lang="ts">
import {onMounted} from 'vue'
import {useI18n} from '@/i18n'
import {ensureLoaded, isOpenAsTab, type RefKind, setOpenAsTabMode} from './references'

// Флажок «Открывать как вкладку» окна справочника: запоминается отдельно для каждого справочника
const props = defineProps<{ reference: RefKind }>()
const {t} = useI18n()

onMounted(() => void ensureLoaded())

const onChange = (e: Event): void => void setOpenAsTabMode(props.reference, (e.target as HTMLInputElement).checked)
</script>

<template>
  <label class="open-as-tab">
    <input type="checkbox" data-test="open-as-tab" :checked="isOpenAsTab(reference)" @change="onChange">
    {{ t('catalog.open_as_tab') }}
  </label>
</template>

<style scoped>
.open-as-tab { display: inline-flex; align-items: center; gap: 6px; margin-right: auto; white-space: nowrap; cursor: pointer; }
</style>
