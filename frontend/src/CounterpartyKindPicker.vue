<script lang="ts" setup>
import {computed, onMounted} from 'vue'
import {kinds} from './api/cache'
import ListPicker, {ListOption} from './ListPicker.vue'
import {t} from './i18n'

// Единое поле выбора: вид контрагента (код и наименование, поиск, кнопка «+ Добавить», Insert). v-model — код вида;
// emptyLabel добавляет первым пунктом пустой выбор (код ''). Ошибку загрузки справочника показывает вызывающий через @error.
defineProps<{ id?: string, emptyLabel?: string, placeholder?: string, disabled?: boolean }>()
const model = defineModel<string>({required: true})
const emit = defineEmits<{ error: [e: unknown] }>()

const cache = kinds('counterparty_kinds')
const options = computed((): ListOption[] => (cache.data.value ?? []).map(k => ({value: k.code, code: k.code, title: k.name})))

onMounted(() => cache.get().catch(e => emit('error', e)))
</script>

<template>
  <ListPicker :id="id" v-model="model" :create="['counterparty_kind']" :options="options" empty-value="" :empty-label="emptyLabel"
              :placeholder="placeholder ?? t('picker.none')" :disabled="disabled"/>
</template>
