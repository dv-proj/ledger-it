<script setup lang="ts">
import {computed, provide} from 'vue'
import {TAB_ACTIVE} from './active'
import type {Tab} from './store'

// Панель сохраняемой вкладки (keepAlive): смонтирована, пока вкладка открыта; неактивная только скрыта
// (остается в разметке и раскладке: прокрутка, документ во фрейме и размеры диаграмм сохраняются)
const props = defineProps<{tab: Tab; active: boolean}>()
provide(TAB_ACTIVE, computed(() => props.active))
</script>

<template>
  <div :id="`tabpanel-${tab.id}`" class="content kept" :class="{hidden: !active}" role="tabpanel" :aria-labelledby="`tab-${tab.id}`"
       :aria-hidden="active ? undefined : 'true'" :inert="!active || undefined" data-test="tab-pane">
    <component :is="tab.component" v-bind="tab.props"/>
  </div>
</template>
