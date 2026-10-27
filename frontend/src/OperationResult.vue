<script lang="ts" setup>
import type {TransactionResponse} from './api'
import PostingsView from './PostingsView.vue'
import {t} from './i18n'

// Результат операции: созданная (или рассчитанная при dry_run) операция с проводками и предупреждения API.
defineProps<{ result: TransactionResponse, dryRun?: boolean }>()
</script>

<template>
  <div class="result">
    <p class="head">
      {{ dryRun ? t('op.resultDry') : t('op.resultDone', {id: result.transaction?.id ?? ''}) }}
      <span v-if="result.replayed" class="warn"> {{ t('op.replayed') }}</span>
    </p>
    <PostingsView v-if="result.transaction?.postings.length" :postings="result.transaction.postings"/>
    <p v-else class="muted">{{ t('op.noPostings') }}</p>
    <ul v-if="result.warnings.length" class="warn">
      <li v-for="w in result.warnings" :key="w">{{ w }}</li>
    </ul>
  </div>
</template>

<style scoped>
.result {
  grid-column: 1 / -1;
}

.head {
  margin: 0 0 0.4rem;
  font-weight: 600;
}

.muted {
  color: var(--muted);
}

.warn {
  color: var(--danger-text);
}
</style>
