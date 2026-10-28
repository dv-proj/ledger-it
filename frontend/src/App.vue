<script lang="ts" setup>
import {nextTick, onMounted, onUnmounted, ref, watch, computed} from 'vue'
import {ChooseExportPath, ChooseImportPath, CreateDB, CreateTestDB, OpenDB, SaveLastExportPath, Status} from '../wailsjs/go/desktop/App'
import {desktop} from '../wailsjs/go/models'
import {EventsOff, EventsOn} from '../wailsjs/runtime'
import AboutDialog from './AboutDialog.vue'
import ExportDialog from './ExportDialog.vue'
import HistoryWindow from './HistoryWindow.vue'
import AccountsTab from './AccountsTab.vue'
import CounterpartyKindsTab from './CounterpartyKindsTab.vue'
import DictTab from './DictTab.vue'
import InitDialog from './InitDialog.vue'
import LanguageSelect from './LanguageSelect.vue'
import KindsTab from './KindsTab.vue'
import ManualTransactionDialog from './ManualTransactionDialog.vue'
import OperationDialog from './OperationDialog.vue'
import PeriodsTab from './PeriodsTab.vue'
import PricesTab from './PricesTab.vue'
import ReportTab from './ReportTab.vue'
import TransactionsTab from './TransactionsTab.vue'
import {operationById, operations, OpSpec} from './operations'
import {reports} from './reports'
import SettingsDialog from './SettingsDialog.vue'
import {ApiError, accountApi, errorText, exportApi} from './api'
import Icon from './Icon.vue'
import StatusBar from './StatusBar.vue'
import {t} from './i18n'
import {iconPrefix} from './tabIcons'

// Совпадают с desktop.EventDBChanged и событиями меню в Go.
const eventDBChanged = 'db:changed'
const eventAbout = 'about:open'
const eventHistory = 'history:open'
const eventSettings = 'settings:open'
const eventExport = 'export:open'
const eventChartExport = 'chart-export:open'
const eventChartImport = 'chart-import:open'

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
  {id: 'journal', title: 'tabs.journal', closable: false},
]

const tabEvents: Record<string, string> = {
  'commodities:open': 'commodities',
  'warehouses:open': 'warehouses',
  'counterparties:open': 'counterparties',
  'counterpartyKinds:open': 'counterpartyKinds',
  'kinds:open': 'kinds',
  'prices:open': 'prices',
  'periods:open': 'periods',
  // отчёты: report:<id> → вкладка report-<id>
  ...Object.fromEntries(reports.map(r => [`report:${r.id}`, `report-${r.id}`])),
}

// Заголовок вкладки по id: отчёты берут название из описания.
function tabTitle(id: string): string {
  return id.startsWith('report-') ? reports.find(r => `report-${r.id}` === id)!.title : 'tabs.' + id
}

// Диалоги операций, открываемые событиями меню op:<id>.
const opEvents = [...operations.map(o => o.id), 'manual']
const activeOp = ref<OpSpec | null>(null)
const manualOpen = ref(false)


const status = ref<desktop.DBStatus | null>(null)
// revision растёт при каждом открытии/закрытии БД: вкладки по нему перечитывают данные.
const revision = ref(0)
const showingAbout = ref(false)
const showingHistory = ref(false)
const editingSettings = ref(false)
const exporting = ref(false)
// notice — сообщение в строке состояния (результат экспорта); сбрасывается при смене БД.
const notice = ref('')
// needInit — в открытой БД не выполнена инициализация (System.Init); initOpen — показан диалог инициализации.
const needInit = ref(false)
const initOpen = ref(false)

// Проверка инициализации: до System.Init методы данных отвечают NOT_INITIALIZED.
async function checkInit() {
  needInit.value = false
  initOpen.value = false
  if (!status.value?.path) return
  try {
    await accountApi.tree({root_id: '0', max_depth: 1})
  } catch (e) {
    if (e instanceof ApiError && e.name === 'NOT_INITIALIZED') needInit.value = initOpen.value = true
  }
}

function initialized() {
  needInit.value = initOpen.value = false
  revision.value++
}

// openTabs — id открытых закрываемых вкладок в порядке открытия.
const openTabs = ref<string[]>([])
const tabs = computed<TabDef[]>(() => [
  ...fixedTabs,
  ...openTabs.value.map(id => ({id, title: tabTitle(id), closable: true})),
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

async function chartExport() {
  const path = await ChooseExportPath('chart-of-accounts.json', 'json')
  if (!path) return
  try {
    const r = await exportApi.exportChart({path})
    await SaveLastExportPath(r.path || path)
    notice.value = t('chart.export.done', {count: r.accounts, path: r.path || path})
  } catch (e) {
    notice.value = errorText(e)
  }
}

async function chartImport() {
  const path = await ChooseImportPath()
  if (!path) return
  try {
    const r = await exportApi.importChart({path})
    await SaveLastExportPath(path)
    notice.value = t('chart.import.done', {count: r.accounts})
    revision.value++
  } catch (e) {
    notice.value = errorText(e)
  }
}

onMounted(async () => {
  EventsOn(eventDBChanged, (st: desktop.DBStatus) => {
    status.value = st
    revision.value++
    notice.value = ''
    openTabs.value = []
    activeTab.value = 'accounts'
    void checkInit()
  })
  EventsOn(eventSettings, () => {
    editingSettings.value = true
  })
  EventsOn(eventExport, () => {
    exporting.value = true
  })
  EventsOn(eventChartExport, () => void chartExport())
  EventsOn(eventChartImport, () => void chartImport())
  EventsOn(eventHistory, () => {
    showingHistory.value = true
  })
  EventsOn(eventAbout, () => {
    showingAbout.value = true
  })
  for (const [event, id] of Object.entries(tabEvents)) EventsOn(event, () => openTab(id))
  for (const id of opEvents) {
    EventsOn(`op:${id}`, () => {
      if (id === 'manual') manualOpen.value = true
      else activeOp.value = operationById(id) ?? null
    })
  }
  status.value = await Status()
  await checkInit()
})

onUnmounted(() => EventsOff(eventDBChanged, eventExport, eventChartExport, eventChartImport, eventAbout, eventHistory, eventSettings, ...Object.keys(tabEvents), ...opEvents.map(id => `op:${id}`)))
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
      <LanguageSelect/>
    </main>

    <main v-else-if="needInit" class="center welcome">
      <h1>{{ t('init.needed') }}</h1>
      <p class="muted">{{ t('init.neededHint') }}</p>
      <div class="actions">
        <button class="primary" @click="initOpen = true">{{ t('init.run') }}</button>
      </div>
      <LanguageSelect/>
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
        <AccountsTab v-if="activeTab === 'accounts'" :revision="revision"/>
        <DictTab v-else-if="activeTab === 'commodities'" kind="commodity" :revision="revision"/>
        <DictTab v-else-if="activeTab === 'warehouses'" kind="warehouse" :revision="revision"/>
        <DictTab v-else-if="activeTab === 'counterparties'" kind="counterparty" :revision="revision"/>
        <CounterpartyKindsTab v-else-if="activeTab === 'counterpartyKinds'" :revision="revision"/>
        <TransactionsTab v-else-if="activeTab === 'journal'" :revision="revision"/>
        <PricesTab v-else-if="activeTab === 'prices'" :revision="revision"/>
        <PeriodsTab v-else-if="activeTab === 'periods'" :revision="revision"/>
        <ReportTab v-else-if="activeTab.startsWith('report-')" :key="activeTab" :report="activeTab.slice(7)" :revision="revision"/>
        <KindsTab v-else-if="activeTab === 'kinds'" :revision="revision"/>
      </section>
    </main>

    <StatusBar :path="status?.path ?? ''" :revision="revision" :notice="notice"/>
  </div>

  <OperationDialog v-if="activeOp" :key="activeOp.id" :spec="activeOp" @close="activeOp = null" @done="revision++"/>
  <ManualTransactionDialog v-if="manualOpen" @close="manualOpen = false" @done="revision++"/>
  <InitDialog v-if="initOpen" @close="initOpen = false" @done="initialized"/>
  <ExportDialog v-if="exporting" @close="exporting = false" @done="m => notice = m"/>
  <SettingsDialog v-if="editingSettings" @close="editingSettings = false"/>
  <HistoryWindow v-if="showingHistory" @close="showingHistory = false"/>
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
