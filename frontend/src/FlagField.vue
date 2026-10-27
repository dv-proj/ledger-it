<script lang="ts" setup>
// Флаг (да/нет): единый элемент ввода признаков в диалогах и таблицах («Автоматическое списание»,
// «Покупатель», «Списать в расход»). v-model — boolean; label — подпись справа от флажка (необязательна,
// в таблицах подпись дает заголовок колонки).
defineProps<{ id?: string, label?: string, disabled?: boolean }>()

const value = defineModel<boolean>({required: true})
</script>

<template>
  <label class="flag">
    <input :id="id" v-model="value" type="checkbox" :disabled="disabled"/>
    <span v-if="label">{{ label }}</span>
  </label>
</template>

<style scoped>
.flag {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  justify-self: start;
  padding: 0.3rem 0;
  color: var(--text);
  cursor: pointer;
}

.flag input {
  width: 1rem;
  height: 1rem;
  margin: 0;
  accent-color: var(--accent);
}
</style>
