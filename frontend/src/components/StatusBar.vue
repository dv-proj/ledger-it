<script setup lang="ts">
import {useI18n} from '@/i18n'
import {useShell} from '@/shell/store'

const {t, language} = useI18n()
const {dbPath, hasDatabase} = useShell()
</script>

<template>
  <footer class="status-bar">
    <span class="db">{{ hasDatabase ? t('status.db', {path: dbPath}) : t('status.no_db') }}</span>
    <span class="lang">{{ language }}</span>
  </footer>
</template>

<style scoped>
.status-bar { display: flex; justify-content: space-between; gap: 12px; padding: 2px 8px; background: var(--chrome-bg); border-top: 1px solid var(--border); }
.db { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
