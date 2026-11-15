<script setup lang="ts">
import {type CommandId, useCommands} from '@/commands'
import {useI18n} from '@/i18n'
import AppIcon from './AppIcon.vue'

const {t} = useI18n()
const commands = useCommands()
const ids: CommandId[] = ['db.open', 'db.create', 'db.close']
</script>

<template>
  <div class="toolbar" role="toolbar" :aria-label="t('toolbar.label')">
    <template v-for="id in ids" :key="id">
      <button
        v-if="commands[id].icon"
        type="button"
        class="tool"
        :title="t(commands[id].labelKey)"
        :aria-label="t(commands[id].labelKey)"
        :disabled="!commands[id].enabled.value"
        @click="commands[id].run()"
      >
        <AppIcon :name="commands[id].icon!"/>
      </button>
    </template>
  </div>
</template>

<style scoped>
.toolbar { display: flex; gap: 2px; padding: 3px 6px; background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
.tool { display: flex; padding: 4px; border: 1px solid transparent; border-radius: 3px; background: none; color: inherit; }
.tool:hover:not(:disabled) { background: var(--hover); border-color: var(--border); }
.tool:disabled { color: var(--text-disabled); }
</style>
