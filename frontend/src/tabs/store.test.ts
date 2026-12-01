import {defineComponent} from 'vue'
import {describe, expect, it} from 'vitest'
import {createTabsStore} from './store'

const Dummy = defineComponent({template: '<div/>'})
const tab = (id: string) => ({id, title: id, component: Dummy})

describe('tabs store', () => {
  it('starts with no tabs', () => {
    const s = createTabsStore()
    expect(s.tabs.value).toEqual([])
    expect(s.active.value).toBeUndefined()
  })

  it('clear removes all tabs, including non-closable ones', () => {
    const s = createTabsStore()
    s.open({...tab('a'), closable: false})
    s.clear()
    expect(s.tabs.value).toEqual([])
    expect(s.activeId.value).toBe('')
  })

  it('open активирует и не дублирует вкладку', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.open(tab('a'))
    expect(s.tabs.value.map((x) => x.id)).toEqual(['a', 'b'])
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
    expect(s.tabs.value).toHaveLength(0)
    s.close('a')
    expect(s.tabs.value).toEqual([])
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
    expect(s.tabs.value[0]?.closable).toBe(true)
  })

  it('некрываемая вкладка не закрывается', () => {
    const s = createTabsStore()
    s.open({...tab('a'), closable: false})
    s.close('a')
    expect(s.tabs.value.map((x) => x.id)).toEqual(['a'])
  })

  it('onClose вызывается для закрытой вкладки и для всех вкладок при clear', () => {
    const s = createTabsStore()
    const closed: string[] = []
    const withClose = (id: string) => ({...tab(id), onClose: () => closed.push(id)})
    s.open(withClose('a'))
    s.open(withClose('b'))
    s.open({...withClose('c'), closable: false})
    s.close('a')
    expect(closed).toEqual(['a'])
    s.close('c')
    expect(closed).toEqual(['a'])
    s.clear()
    expect(closed).toEqual(['a', 'b', 'c'])
  })

  it('закрытие крайней правой активной активирует левого соседа', () => {
    const s = createTabsStore()
    s.open(tab('a'))
    s.open(tab('b'))
    s.close('b')
    expect(s.activeId.value).toBe('a')
  })
})
