import {mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, nextTick, onMounted, onUnmounted, ref} from 'vue'
import {openAccountsTab} from '@/accounts/openTab'
import {setLanguage} from '@/i18n'
import TabPanel from './TabPanel.vue'
import {useTabs} from './store'
import {whileTabShown} from './active'

vi.mock('@/api/shell')
vi.mock('@/api/rpc')

const Body = defineComponent({template: '<p>body</p>'})
const tabs = useTabs()

// Панели теста размонтируются после него: иначе они продолжают показывать вкладки следующих тестов
const panels: VueWrapper[] = []
const mountPanel = (): VueWrapper => {
  const w = mount(TabPanel)
  panels.push(w)
  return w
}

afterEach(() => {
  panels.splice(0).forEach((w) => w.unmount())
  tabs.clear()
})

describe('TabPanel tab titles', () => {
  it('shows the tab icon before the title, a tab without an icon has none', () => {
    setLanguage('en_US')
    tabs.open({id: 'a', title: 'With icon', icon: 'book', component: Body})
    tabs.open({id: 'b', title: 'Plain', component: Body})
    const w = mountPanel()
    const [withIcon, plain] = w.findAll('[role=tab]')
    expect(withIcon!.find('svg[aria-hidden="true"]').exists()).toBe(true)
    expect(withIcon!.text()).toBe('With icon')
    expect(plain!.find('svg').exists()).toBe(false)
  })

  it('appends the title suffix to the title', () => {
    setLanguage('en_US')
    tabs.open({id: 'a', titleKey: 'tabs.trial_balance', titleSuffix: ' (3)', component: Body})
    const w = mountPanel()
    expect(w.find('[role=tab]').text()).toBe('Trial balance (3)')
  })

  it('the non-closable accounts tab gets the tree icon', () => {
    openAccountsTab()
    expect(tabs.tabs.value[0]).toMatchObject({id: 'accounts', icon: 'tree', closable: false})
  })
})

// Счетчики жизненного цикла тестового тела вкладки: монтирования, размонтирования, показы и скрытия
const life = {mounted: 0, unmounted: 0, shown: 0, hidden: 0}
const Counted = defineComponent({
  props: {label: {type: String, default: ''}},
  setup() {
    const clicks = ref(0)
    onMounted(() => life.mounted++)
    onUnmounted(() => life.unmounted++)
    whileTabShown(() => life.shown++, () => life.hidden++)
    return {clicks}
  },
  template: '<button class="counter" @click="clicks++">{{ label }}:{{ clicks }}</button>',
})

describe('TabPanel keep-alive tabs', () => {
  beforeEach(() => Object.assign(life, {mounted: 0, unmounted: 0, shown: 0, hidden: 0}))

  const activateTab = async (id: string) => {
    tabs.activate(id)
    await nextTick()
  }

  it('keeps a keep-alive tab mounted with its state while another tab is active', async () => {
    tabs.open({id: 'report', title: 'Report', component: Counted, props: {label: 'r'}, keepAlive: true})
    const w = mountPanel()
    await w.find('#tabpanel-report .counter').trigger('click')
    expect(w.find('#tabpanel-report .counter').text()).toBe('r:1')
    tabs.open({id: 'plain', title: 'Plain', component: Body})
    await nextTick()
    const pane = w.find('#tabpanel-report')
    expect(pane.exists()).toBe(true)
    expect(pane.classes()).toContain('hidden')
    expect(pane.attributes('aria-hidden')).toBe('true')
    await activateTab('report')
    expect(w.find('#tabpanel-report').classes()).not.toContain('hidden')
    expect(w.find('#tabpanel-report .counter').text()).toBe('r:1')
    expect(life).toEqual({mounted: 1, unmounted: 0, shown: 2, hidden: 1})
  })

  it('recreates an ordinary tab on every activation', async () => {
    tabs.open({id: 'a', title: 'A', component: Counted, props: {label: 'a'}})
    const w = mountPanel()
    await w.find('.counter').trigger('click')
    tabs.open({id: 'b', title: 'B', component: Body})
    await nextTick()
    expect(w.find('.counter').exists()).toBe(false)
    await activateTab('a')
    expect(w.find('.counter').text()).toBe('a:0')
    expect(life.mounted).toBe(2)
    expect(life.unmounted).toBe(1)
  })

  it('destroys a keep-alive tab when it is closed or all tabs are cleared', async () => {
    tabs.open({id: 'r1', title: 'R1', component: Counted, keepAlive: true})
    tabs.open({id: 'r2', title: 'R2', component: Counted, keepAlive: true})
    const w = mountPanel()
    expect(life.mounted).toBe(2)
    tabs.close('r1')
    await nextTick()
    expect(w.find('#tabpanel-r1').exists()).toBe(false)
    expect(life.unmounted).toBe(1)
    tabs.clear()
    await nextTick()
    expect(w.find('[data-test=tab-pane]').exists()).toBe(false)
    expect(life.unmounted).toBe(2)
    // r1 ни разу не показывалась; показанная r2 при удалении отпускает слушателей
    expect(life.shown).toBe(1)
    expect(life.hidden).toBe(1)
  })
})
