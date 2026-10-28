<script lang="ts" setup>
import {ref} from 'vue'
import PatternInput from './PatternInput.vue'

// Поле даты. v-model — число API YYYYMMDD (0 — пусто); показ и ввод — по шаблону даты из настроек БД
// (datefmt.ts, PatternInput.vue).
defineProps<{ id?: string }>()
const model = defineModel<number>({required: true})
const inner = ref<InstanceType<typeof PatternInput> | null>(null)
defineExpose({focus: () => inner.value?.focus()})
</script>

<template>
  <PatternInput :id="id" ref="inner" v-model="model" kind="date"/>
</template>
