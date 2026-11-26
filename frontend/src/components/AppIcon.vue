<script setup lang="ts">
import {computed} from 'vue'
import {ICONS, isIconName} from '@/icons/registry'

// Декоративная иконка из реестра; неизвестное имя - ничего не рисуется
const props = withDefaults(defineProps<{ name: string; size?: number }>(), {size: 16})
const paths = computed(() => (isIconName(props.name) ? ICONS[props.name] : undefined))
</script>

<template>
  <svg v-if="paths" class="icon" viewBox="0 0 24 24" :width="size" :height="size" fill="none" stroke="currentColor"
       stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
    <path v-for="d in paths" :key="d" :d="d"/>
  </svg>
</template>

<style scoped>
.icon { flex: none; }
</style>
