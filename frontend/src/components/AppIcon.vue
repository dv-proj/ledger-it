<script setup lang="ts">
import {ICONS, type IconName} from './icons'

defineProps<{ name: IconName }>()
</script>

<template>
  <svg class="icon" viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor"
       stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path v-for="d in ICONS[name]" :key="d" :d="d"/>
  </svg>
</template>
