<script setup lang="ts">
import {useI18n} from '@/i18n'
import BaseDialog from './BaseDialog.vue'

defineProps<{ title: string; text: string; confirmLabel?: string }>()
const emit = defineEmits<{ answer: [ok: boolean] }>()

const {t} = useI18n()
</script>

<template>
  <BaseDialog :title="title" @close="emit('answer', false)">
    <p class="text">{{ text }}</p>
    <template #footer>
      <button type="button" class="btn" @click="emit('answer', true)">{{ confirmLabel ?? t('dialog.ok') }}</button>
      <button type="button" class="btn" @click="emit('answer', false)">{{ t('dialog.cancel') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.text { margin: 0; white-space: pre-wrap; }
</style>
