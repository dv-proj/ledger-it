<script lang="ts" setup>
import {onMounted, ref} from 'vue'
import {Language, Languages, SetLanguage} from '../wailsjs/go/desktop/App'
import {t} from './i18n'

// Выбор языка интерфейса в стартовых окнах. Начальное значение — текущий язык. Смена сохраняет язык и перезапускает
// приложение (SetLanguage); создание БД и тестовой БД после перезапуска идёт на выбранном языке. Названия языков — коды.
const current = ref('')
const languages = ref<string[]>([])

onMounted(async () => {
  languages.value = await Languages()
  current.value = await Language()
})

async function change() {
  await SetLanguage(current.value)
}
</script>

<template>
  <div class="lang">
    <label for="lang-select">{{ t('menu.language') }}</label>
    <select id="lang-select" v-model="current" @change="change">
      <option v-for="code in languages" :key="code" :value="code">{{ code }}</option>
    </select>
  </div>
</template>

<style scoped>
.lang {
  display: flex;
  gap: 8px;
  align-items: center;
  justify-content: center;
}
</style>
