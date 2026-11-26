import {mount} from '@vue/test-utils'
import {afterEach, describe, expect, it, vi} from 'vitest'
import {defineComponent} from 'vue'
import {openAccountsTab} from '@/accounts/openTab'
import {setLanguage} from '@/i18n'
import TabPanel from './TabPanel.vue'
import {useTabs} from './store'

vi.mock('@/api/shell')
vi.mock('@/api/rpc')

const Body = defineComponent({template: '<p>body</p>'})
const tabs = useTabs()

afterEach(() => tabs.clear())

describe('TabPanel tab titles', () => {
  it('shows the tab icon before the title, a tab without an icon has none', () => {
    setLanguage('en_US')
    tabs.open({id: 'a', title: 'With icon', icon: 'book', component: Body})
    tabs.open({id: 'b', title: 'Plain', component: Body})
    const w = mount(TabPanel)
    const [withIcon, plain] = w.findAll('[role=tab]')
    expect(withIcon!.find('svg[aria-hidden="true"]').exists()).toBe(true)
    expect(withIcon!.text()).toBe('With icon')
    expect(plain!.find('svg').exists()).toBe(false)
  })

  it('the non-closable accounts tab gets the tree icon', () => {
    openAccountsTab()
    expect(tabs.tabs.value[0]).toMatchObject({id: 'accounts', icon: 'tree', closable: false})
  })
})
