<script setup lang="ts">
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import BaseDialog from './BaseDialog.vue'

defineEmits<{ close: [] }>()

const {t} = useI18n()
const {version} = useShell()
</script>

<template>
  <BaseDialog :title="t('dialog.about.title')" @close="$emit('close')">
    <h2 class="app-title">{{ t('app.title') }}</h2>
    <p>{{ t('dialog.about.text') }}</p>
    <p>{{ t('dialog.about.version', {version}) }}</p>
  </BaseDialog>
</template>

<style scoped>
.app-title { margin: 0 0 8px; font-size: 16px; }
p { margin: 4px 0; }
</style>
