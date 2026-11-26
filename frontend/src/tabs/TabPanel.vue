<script setup lang="ts">
import AppIcon from '@/components/AppIcon.vue'
import {useI18n} from '@/i18n'
import StartPanel from './StartPanel.vue'
import {type Tab, useTabs} from './store'

const {t} = useI18n()
const {tabs, activeId, active, activate, close} = useTabs()

const titleOf = (tab: Tab) => (tab.titleKey ? t(tab.titleKey) : (tab.title ?? tab.id))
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
        ><AppIcon v-if="tab.icon" :name="tab.icon"/>{{ titleOf(tab) }}</button>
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
    <div v-if="active" :id="`tabpanel-${active.id}`" class="content" role="tabpanel" :aria-labelledby="`tab-${active.id}`">
      <component :is="active.component" :key="active.id" v-bind="active.props"/>
    </div>
    </template>
  </section>
</template>

<style scoped>
.tab-panel { display: flex; flex-direction: column; min-height: 0; flex: 1; }
.strip { display: flex; background: var(--chrome-bg); border-bottom: 1px solid var(--border); }
.tab { display: flex; align-items: center; border-right: 1px solid var(--border); }
.tab.active { background: var(--content-bg); box-shadow: inset 0 2px 0 var(--accent); }
.tab-title, .tab-close { border: 0; background: none; color: inherit; font: inherit; padding: 5px 10px; }
.tab-title { display: flex; align-items: center; gap: 6px; }
.tab-close { padding: 2px 6px; margin-right: 4px; border-radius: 3px; }
.tab-close:hover { background: var(--hover); }
.content { flex: 1; min-height: 0; display: flex; flex-direction: column; overflow: auto; background: var(--content-bg); user-select: text; cursor: auto; }
</style>
