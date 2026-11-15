import {defineComponent} from 'vue'
import {describe, expect, it} from 'vitest'
import {createTabsStore} from './store'

const Dummy = defineComponent({template: '<div/>'})
const tab = (id: string) => ({id, title: id, component: Dummy})

describe('tabs store', () => {
  it('начинается с некрываемой Home', () => {
    const s = createTabsStore()
    expect(s.tabs.value.map((x) => x.id)).toEqual(['home'])
    s.close('home')
    expect(s.tabs.value).toHaveLength(1)
  })

  it('open активирует и не дублирует вкладку', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.open(tab('a'))
    expect(s.tabs.value.map((x) => x.id)).toEqual(['home', 'a', 'b'])
    expect(s.activeId.value).toBe('a')
  })

  it('close активирует соседа', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.activate('a')
    s.close('a')
    expect(s.activeId.value).toBe('b')
    s.close('b')
    expect(s.activeId.value).toBe('home')
  })

  it('закрытие неактивной вкладки не меняет активную', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.close('a')
    expect(s.activeId.value).toBe('b')
  })

  it('closable: undefined даёт закрываемую вкладку', () => {
    const s = createTabsStore()
    s.open({...tab('a'), closable: undefined})
    expect(s.tabs.value[1]?.closable).toBe(true)
  })

  it('некрываемая вкладка не закрывается', () => {
    const s = createTabsStore()
    s.open({...tab('a'), closable: false})
    s.close('a')
    expect(s.tabs.value.map((x) => x.id)).toEqual(['home', 'a'])
  })

  it('закрытие крайней правой активной активирует левого соседа', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.close('b')
    expect(s.activeId.value).toBe('a')
  })
})
