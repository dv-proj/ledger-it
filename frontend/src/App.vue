<script lang="ts" setup>
import {onMounted, onUnmounted, ref} from 'vue'
import {Status} from '../wailsjs/go/desktop/App'
import {EventsOff, EventsOn} from '../wailsjs/runtime'
import StatusBar from './StatusBar.vue'

// Заготовка: окно с меню (меню строит Go) и строкой состояния. Путь БД приходит событием db:changed.
const path = ref('')
const notice = ref('')

function apply(st: { path?: string, error?: string } | null) {
  path.value = st?.path ?? ''
  notice.value = st?.error ?? ''
}

onMounted(async () => {
  EventsOn('db:changed', apply)
  apply(await Status())
})
onUnmounted(() => EventsOff('db:changed'))
</script>

<template>
  <div class="app">
    <main class="content"></main>
    <StatusBar :path="path" :notice="notice"/>
  </div>
</template>

<style scoped>
.app {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.content {
  flex: 1;
  min-height: 0;
}
</style>
