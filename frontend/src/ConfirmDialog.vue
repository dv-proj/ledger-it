<script lang="ts" setup>
import {ref} from 'vue'
import {errorText} from './api'
import BaseDialog from './BaseDialog.vue'

// Универсальное подтверждение действия (удаление и т. п.): message — вопрос, action — вызов API; ошибка вызова
// показывается в диалоге, при успехе диалог сообщает done.
const props = defineProps<{ title: string, message: string, note?: string, action: () => Promise<unknown> }>()

const emit = defineEmits<{ close: [], done: [] }>()

const error = ref('')
const busy = ref(false)

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await props.action()
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
  if (!error.value) emit('done')
}

</script>

<template>
  <BaseDialog name="confirm" :title="title" :busy="busy" :error="error" @ok="submit" @cancel="emit('close')">
    <p class="text">{{ message }}</p>
    <p v-if="note" class="text muted">{{ note }}</p>
  </BaseDialog>
</template>

<style scoped>
.text {
  grid-column: 1 / -1;
  margin: 0;
}

.muted {
  color: var(--muted);
}
</style>
