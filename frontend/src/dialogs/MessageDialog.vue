<script setup lang="ts">
import BaseDialog from './BaseDialog.vue'

defineProps<{ title: string; text: string }>()
defineEmits<{ close: [] }>()
</script>

<template>
  <BaseDialog :title="title" @close="$emit('close')">
    <p class="text">{{ text }}</p>
  </BaseDialog>
</template>

<style scoped>
.text { margin: 0; white-space: pre-wrap; }
</style>
