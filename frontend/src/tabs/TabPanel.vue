<script setup lang="ts">
import AppIcon from '@/components/AppIcon.vue'
import {computed} from 'vue'
import {useI18n} from '@/i18n'
import StartPanel from './StartPanel.vue'
import TabPane from './TabPane.vue'
import {type Tab, useTabs} from './store'

const {t} = useI18n()
const {tabs, activeId, active, activate, close} = useTabs()
// Сохраняемые вкладки (отчеты) смонтированы, пока открыты: при переключении только скрываются.
// Остальные вкладки показываются только активными и создаются заново при каждой активации
const keptTabs = computed(() => tabs.value.filter((tab) => tab.keepAlive))

const titleOf = (tab: Tab) => (tab.titleKey ? t(tab.titleKey) : (tab.title ?? tab.id)) + (tab.titleSuffix ?? '')
</script>

<template>
  <section class="tab-panel">
    <StartPanel v-if="tabs.length === 0"/>
    <template v-else>
    <div class="strip" role="tablist">
      <div v-for="tab in tabs" :key="tab.id" class="tab" :class="{active: tab.id === activeId}">
        <button
          type="button"
          role="tab"
          class="tab-title"
          :id="`tab-${tab.id}`"
          :aria-selected="tab.id === activeId"
          :aria-controls="`tabpanel-${tab.id}`"
          :tabindex="tab.id === activeId ? 0 : -1"
          @click="activate(tab.id)"
          :title="titleOf(tab)"
        ><AppIcon v-if="tab.icon" :name="tab.icon"/><span class="tab-text">{{ titleOf(tab) }}</span></button>
        <button
          v-if="tab.closable"
          type="button"
          class="tab-close"
          :aria-label="t('tabs.close')"
          :title="t('tabs.close')"
          @click="close(tab.id)"
        >×</button>
      </div>
    </div>
    <div class="panes">
      <TabPane v-for="tab in keptTabs" :key="tab.id" :tab="tab" :active="tab.id === activeId"/>
      <div v-if="active && !active.keepAlive" :id="`tabpanel-${active.id}`" class="content" role="tabpanel" :aria-labelledby="`tab-${active.id}`">
        <component :is="active.component" :key="active.id" v-bind="active.props"/>
      </div>
    </div>
    </template>
  </section>
</template>

<style scoped>
.tab-panel { display: flex; flex-direction: column; min-height: 0; flex: 1; }
/* Вкладки, не уместившиеся в ширину окна, переносятся в следующие ряды: все видны без прокрутки. */
.strip { display: flex; flex-wrap: wrap; flex: none; background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
.tab { display: flex; align-items: center; min-width: 0; max-width: 260px; border-right: 1px solid var(--border);
  box-shadow: inset 0 -1px 0 var(--border); }
.tab.active { background: var(--content-bg); box-shadow: inset 0 2px 0 var(--accent); }
.tab-title, .tab-close { border: 0; background: none; color: inherit; font: inherit; padding: 5px 10px; }
.tab-title { display: flex; align-items: center; gap: 6px; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.tab-text { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.tab-close { flex: none; padding: 2px 6px; margin-right: 4px; border-radius: 3px; }
.tab-close:hover { background: var(--hover); }
/* Панели вкладок лежат в одной ячейке сетки друг над другом; скрытая сохраняемая вкладка не видна, но сохраняет раскладку */
.panes { flex: 1; min-height: 0; display: grid; grid-template: minmax(0, 1fr) / minmax(0, 1fr); }
.panes > .content { grid-area: 1 / 1; }
.content.hidden { visibility: hidden; }
.content { flex: 1; min-height: 0; display: flex; flex-direction: column; overflow: auto; background: var(--content-bg); user-select: text; cursor: auto; }
</style>
