<script lang="ts" setup>
import {QuickEntity, quickLabelKey} from './quickCreate'
import {t} from './i18n'

// Нижняя строка выпадающего списка поля выбора: кнопки быстрого добавления элемента справочника (по одной на
// сущность из entities). Кнопка не отнимает фокус у поля поиска списка; то же действие первой кнопки — Insert.
defineProps<{ entities: QuickEntity[] }>()

const emit = defineEmits<{ add: [entity: QuickEntity] }>()
</script>

<template>
  <div class="add-row">
    <button v-for="(e, i) in entities" :key="e" type="button" :title="i === 0 ? 'Insert' : ''"
            @mousedown.prevent="emit('add', e)">+ {{ t(quickLabelKey(e)) }}
    </button>
  </div>
</template>

<style scoped>
.add-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
  padding: 0.35rem 0.4rem;
  border-top: 1px solid var(--border);
}

.add-row button {
  padding: 0.2rem 0.6rem;
  font-size: 0.9rem;
}
</style>
