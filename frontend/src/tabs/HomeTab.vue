<script setup lang="ts">
import {useI18n} from '@/i18n'

const {t} = useI18n()
</script>

<template>
  <div class="home">
    <h2>{{ t('app.title') }}</h2>
    <p>{{ t('tabs.home.text') }}</p>
  </div>
</template>

<style scoped>
.home { padding: 16px; }
h2 { margin: 0 0 8px; font-size: 16px; font-weight: 600; }
p { margin: 0; }
</style>
