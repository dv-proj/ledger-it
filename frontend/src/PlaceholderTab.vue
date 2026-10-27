<script lang="ts" setup>
import {t} from './i18n'

// Заглушка вкладки, экран которой появится позже.
defineProps<{ title: string }>()
</script>

<template>
  <div class="placeholder">
    <p>{{ t('tabs.placeholder', {name: t(title)}) }}</p>
  </div>
</template>

<style scoped>
.placeholder {
  padding: 2rem;
  color: var(--muted);
  text-align: center;
}
</style>
