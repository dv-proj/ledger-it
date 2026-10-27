<script lang="ts" setup>
import {nextTick, onMounted, onUnmounted, ref, watch, computed} from 'vue'
import {CreateDB, CreateTestDB, OpenDB, Status} from '../wailsjs/go/desktop/App'
import {desktop} from '../wailsjs/go/models'
import {EventsOff, EventsOn} from '../wailsjs/runtime'
import AboutDialog from './AboutDialog.vue'
import Icon from './Icon.vue'
import PlaceholderTab from './PlaceholderTab.vue'
import StatusBar from './StatusBar.vue'
import {t} from './i18n'
import {iconPrefix} from './tabIcons'

// Совпадают с desktop.EventDBChanged и событиями меню в Go.
const eventDBChanged = 'db:changed'
const eventAbout = 'about:open'

// Реестр вкладок. Постоянные вкладки есть, пока открыта БД; закрываемые открываются событием меню
// (tabEvents: событие → id вкладки) и закрываются кнопкой «×». Экраны данных подключаются сюда:
// component — компонент вкладки (получает revision), пока его нет — заглушка.
interface TabDef {
  id: string
  // ключ i18n названия вкладки
  title: string
  closable: boolean
}

const fixedTabs: TabDef[] = [
  {id: 'accounts', title: 'tabs.accounts', closable: false},
  {id: 'operations', title: 'tabs.operations', closable: false},
]

const tabEvents: Record<string, string> = {
  'commodities:open': 'commodities',
  'counterparties:open': 'counterparties',
  'reports:open': 'reports',
}

const status = ref<desktop.DBStatus | null>(null)
// revision растёт при каждом открытии/закрытии БД: вкладки по нему перечитывают данные.
const revision = ref(0)
const showingAbout = ref(false)

// openTabs — id открытых закрываемых вкладок в порядке открытия.
const openTabs = ref<string[]>([])
const tabs = computed<TabDef[]>(() => [
  ...fixedTabs,
  ...openTabs.value.map(id => ({id, title: 'tabs.' + id, closable: true})),
])
const activeTab = ref('accounts')

// Полоса вкладок прокручивается по горизонтали, если вкладки не помещаются; колесо мыши листает её влево-вправо.
const tabBar = ref<HTMLElement | null>(null)

function wheelTabs(e: WheelEvent) {
  if (!tabBar.value || e.deltaX) return
  tabBar.value.scrollLeft += e.deltaY
}

// Активная вкладка всегда видна в полосе.
watch(activeTab, async () => {
  await nextTick()
  tabBar.value?.querySelector('.tab.active')?.scrollIntoView({block: 'nearest', inline: 'nearest'})
})

function openTab(id: string) {
  if (!openTabs.value.includes(id)) openTabs.value.push(id)
  activeTab.value = id
}

function closeTab(id: string) {
  openTabs.value = openTabs.value.filter(x => x !== id)
  if (activeTab.value === id) activeTab.value = 'accounts'
}

onMounted(async () => {
  EventsOn(eventDBChanged, (st: desktop.DBStatus) => {
    status.value = st
    revision.value++
  })
  EventsOn(eventAbout, () => {
    showingAbout.value = true
  })
  for (const [event, id] of Object.entries(tabEvents)) EventsOn(event, () => openTab(id))
  status.value = await Status()
})

onUnmounted(() => EventsOff(eventDBChanged, eventAbout, ...Object.keys(tabEvents)))
</script>

<template>
  <div class="window">
    <header class="toolbar">
      <button class="tool" @click="showingAbout = true">
        <Icon name="info" :size="26"/>
        <span>{{ t('toolbar.about') }}</span>
      </button>
    </header>

    <main v-if="status === null" class="center"></main>

    <main v-else-if="!status.path" class="center welcome">
      <h1>{{ t('app.title') }}</h1>
      <p class="muted">{{ t('welcome.noDb') }}</p>
      <p v-if="status.error" class="error">{{ status.error }}</p>
      <div class="actions">
        <button class="primary" @click="OpenDB">{{ t('welcome.openDb') }}</button>
        <button @click="CreateDB">{{ t('welcome.createDb') }}</button>
        <button @click="CreateTestDB">{{ t('welcome.createTestDb') }}</button>
      </div>
    </main>

    <main v-else class="center tabs">
      <nav ref="tabBar" class="tab-bar" role="tablist" @wheel="wheelTabs">
        <button
            v-for="tab in tabs"
            :key="tab.id"
            role="tab"
            :aria-selected="activeTab === tab.id"
            :class="['tab', {active: activeTab === tab.id}]"
            @click="activeTab = tab.id"
        >{{ iconPrefix(tab.id) }}{{ t(tab.title) }}
          <span v-if="tab.closable" class="close" role="button" :title="t('tabs.close')" @click.stop="closeTab(tab.id)">×</span>
        </button>
      </nav>
      <section class="tab-content">
        <PlaceholderTab v-for="tab in tabs.filter(x => x.id === activeTab)" :key="tab.id" :title="tab.title"/>
      </section>
    </main>

    <StatusBar :path="status?.path ?? ''" :revision="revision"/>
  </div>

  <AboutDialog v-if="showingAbout" @close="showingAbout = false"/>
</template>

<style scoped>
.window {
  display: flex;
  flex-direction: column;
  height: 100%;
}

.toolbar {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0.4rem 0.75rem;
  border-bottom: 1px solid var(--border);
  background: var(--surface);
}

.tool {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.2rem;
  min-width: 5.5rem;
  padding: 0.4rem 0.6rem;
  border-color: transparent;
  background: transparent;
  font-size: 0.85rem;
}

.tool:hover {
  border-color: var(--border);
  background: var(--bg);
}


.center {
  flex: 1;
  min-height: 0;
}

.welcome {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 2rem;
  text-align: center;
}

.welcome h1 {
  margin: 0 0 0.5rem;
  font-size: 1.6rem;
}

.muted {
  color: var(--muted);
  margin: 0 0 1.5rem;
}

.error {
  max-width: 36rem;
  margin: 0 0 1.5rem;
  padding: 0.6rem 1rem;
  border-radius: 6px;
  background: var(--danger-bg);
  color: var(--danger-text);
}

.actions {
  display: flex;
  gap: 0.75rem;
}

.tabs {
  display: flex;
  flex-direction: column;
}

.tab-bar {
  display: flex;
  gap: 0.25rem;
  padding: 0.5rem 0.75rem 0;
  /* Нижняя линия — inset-тень, а не border: активная вкладка перекрывает ее, а overflow не обрезает вкладку. */
  box-shadow: inset 0 -1px 0 var(--border);
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
}

.tab-bar::-webkit-scrollbar {
  display: none;
}

.tab {
  flex: none;
  white-space: nowrap;
  padding: 0.35rem 1rem;
  border-radius: 6px 6px 0 0;
  border-color: transparent;
  background: transparent;
  color: var(--muted);
}

.tab.active {
  border-color: var(--border);
  border-bottom-color: var(--surface);
  background: var(--surface);
  color: var(--text);
}

.close {
  margin-left: 0.5rem;
  padding: 0 0.25rem;
  border-radius: 4px;
  color: var(--muted);
}

.close:hover {
  background: var(--border);
  color: var(--text);
}

.tab-content {
  flex: 1;
  min-height: 0;
  background: var(--surface);
}
</style>
