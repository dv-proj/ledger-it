<script lang="ts" setup>
import {computed, onMounted} from 'vue'
import {KindItem} from './api'
import {kinds} from './api/cache'

// Единое поле выбора значения перечисления (справочная таблица `table` из Dictionary.ListKinds: тип и роль счёта,
// вид единицы учёта, вид контрагента…). v-model — код значения; filter оставляет часть значений; emptyLabel
// добавляет первым пунктом пустой выбор (код ''). Ошибку загрузки справочника показывает вызывающий через @error.
const props = defineProps<{ id?: string, table: string, filter?: (k: KindItem) => boolean, emptyLabel?: string, disabled?: boolean }>()
const model = defineModel<string>({required: true})
const emit = defineEmits<{ error: [e: unknown] }>()

const cache = computed(() => kinds(props.table))
const items = computed(() => (cache.value.data.value ?? []).filter(k => !props.filter || props.filter(k)))

onMounted(() => cache.value.get().catch(e => emit('error', e)))
</script>

<template>
  <select :id="id" v-model="model" :disabled="disabled">
    <option v-if="emptyLabel !== undefined" value="">{{ emptyLabel }}</option>
    <option v-for="k in items" :key="k.code" :value="k.code">{{ k.name }}</option>
    <option v-if="model && !items.some(k => k.code === model)" :value="model">{{ model }}</option>
  </select>
</template>
