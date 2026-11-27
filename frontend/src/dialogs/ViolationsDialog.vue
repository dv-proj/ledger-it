<script setup lang="ts">
import {hotkeyHint} from '@/dialogs/hotkeyHint'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {useI18n} from '@/i18n'

// Сводка нарушений документа после неудачного сохранения или разноски: все сообщения и кнопка OK (Enter, Esc).
// Выносится в body, чтобы клавиши окна не доходили до диалога документа под ним
defineProps<{ title: string; lines: readonly string[] }>()
const emit = defineEmits<{ close: [] }>()

const {t} = useI18n()
</script>

<template>
  <Teleport to="body">
    <BaseDialog :title="title" initial-focus="[data-test='violations-ok']" @close="emit('close')">
      <ul class="lines" data-test="violations-list">
        <li v-for="(line, i) in lines" :key="i">{{ line }}</li>
      </ul>
      <template #footer>
        <button type="button" class="btn" data-test="violations-ok" :title="hotkeyHint(t, 'dialog.hint.close', 'Esc')" @click="emit('close')">{{ t('dialog.ok') }}</button>
      </template>
    </BaseDialog>
  </Teleport>
</template>

<style scoped>
.lines { margin: 0; padding-left: 18px; max-width: 640px; }
.lines li { margin: 0 0 6px; white-space: pre-wrap; }
</style>
