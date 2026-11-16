<script setup lang="ts">
import {useCommands} from '@/commands'
import {useI18n} from '@/i18n'

const {t} = useI18n()
const commands = useCommands()
</script>

<template>
  <div class="start">
    <p>{{ t('start.text') }}</p>
    <div class="buttons">
      <button type="button" class="btn" @click="commands['db.open'].run()">{{ t('start.open_db') }}</button>
      <button type="button" class="btn" @click="commands['db.create'].run()">{{ t('start.create_db') }}</button>
    </div>
  </div>
</template>

<style scoped>
.start { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 12px; background: var(--content-bg); }
p { margin: 0; }
.buttons { display: flex; gap: 12px; }
</style>
