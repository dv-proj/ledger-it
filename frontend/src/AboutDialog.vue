<script lang="ts" setup>
import {onMounted, ref} from 'vue'
import {errorText, systemApi} from './api'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Окно «О программе»: версия сборки и схемы БД приходят от API (System.Version).
const emit = defineEmits<{ close: [] }>()

const version = ref('')
const schema = ref('')
const error = ref('')

onMounted(async () => {
  try {
    const v = await systemApi.version()
    version.value = v.version
    schema.value = String(v.schema_version)
  } catch (e) {
    error.value = errorText(e)
  }
})
</script>

<template>
  <BaseDialog :title="t('about.title')" close-only :error="error" @cancel="emit('close')">
    <p class="line">{{ t('about.text') }}</p>
    <p v-if="version" class="line muted">{{ t('about.version', {version}) }}</p>
    <p v-if="schema" class="line muted">{{ t('about.schema', {schema}) }}</p>
  </BaseDialog>
</template>

<style scoped>
.line {
  grid-column: 1 / -1;
  margin: 0;
}

.muted {
  color: var(--muted);
}
</style>
