<script lang="ts" setup>
import {RegeneratedAccount} from './api'
import BaseDialog from './BaseDialog.vue'
import {t} from './i18n'

// Сообщение после изменения элемента справочника: какие автосчета получили новые коды (regenerated_accounts).
defineProps<{ items: RegeneratedAccount[] }>()
const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <BaseDialog name="regenerated" icon="accounts" :title="t('dict.regenerated')" close-only @cancel="emit('close')">
    <p class="text">{{ t('dict.regeneratedHint', {count: items.length}) }}</p>
    <ul class="text">
      <li v-for="r in items" :key="r.account_id">{{ r.old_full_code }} → {{ r.new_full_code }}</li>
    </ul>
  </BaseDialog>
</template>

<style scoped>
.text {
  grid-column: 1 / -1;
  margin: 0;
}
</style>
