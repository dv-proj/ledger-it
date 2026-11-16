<script setup lang="ts">
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {type MessageKey, useI18n} from '@/i18n'

// Нарушения проведения или снятия проведения; при конфликте курса - кнопки перехода к курсам и к редактору операции
defineProps<{ title: MessageKey; lines: readonly string[]; rateConflict?: boolean; canEdit?: boolean }>()
const emit = defineEmits<{ close: []; openRates: []; edit: [] }>()

const {t} = useI18n()
</script>

<template>
  <BaseDialog :title="t(title)" @close="emit('close')">
    <p v-for="(line, i) in lines" :key="i" class="line" role="alert">{{ line }}</p>
    <template #footer>
      <button v-if="rateConflict" type="button" class="btn" @click="emit('openRates')">{{ t('batches.button.open_rates') }}</button>
      <button v-if="rateConflict && canEdit" type="button" class="btn" @click="emit('edit')">{{ t('batches.button.edit_operation') }}</button>
      <button type="button" class="btn" @click="emit('close')">{{ t('dialog.close') }}</button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.line { margin: 0 0 6px; white-space: pre-wrap; }
</style>
