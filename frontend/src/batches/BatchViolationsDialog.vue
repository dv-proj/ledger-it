<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {type MessageKey, useI18n} from '@/i18n'

// Нарушения проведения или снятия проведения
defineProps<{ title: MessageKey; lines: readonly string[] }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
</script>

<template>
  <BaseDialog :title="t(title)" @close="emit('close')">
    <p v-for="(line, i) in lines" :key="i" class="line" role="alert">{{ line }}</p>
    <template #footer>
      <button type="button" class="btn" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.line { margin: 0 0 6px; white-space: pre-wrap; }
</style>
