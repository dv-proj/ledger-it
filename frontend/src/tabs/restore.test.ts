import {beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent} from 'vue'
import {isRestorable, registerTab, restoreTabs, snapshotTabs} from './restore'
import {useTabs} from './store'

vi.mock('@/api/shell')

const C = defineComponent({template: '<div/>'})
const open = (id: string) => () => useTabs().open({id, title: id, component: C})

describe('tab restore registry', () => {
  beforeEach(() => {
    useTabs().clear()
    registerTab('r1', open('r1'))
    registerTab('r2', open('r2'))
  })

  it('restores in saved order, skips unknown ids and activates the saved one', () => {
    const n = restoreTabs({db_path: '/d', ids: ['r2', 'zz', 'r1'], active: 'r2'} as never, '/d')
    expect(n).toBe(2)
    expect(useTabs().tabs.value.map((t) => t.id)).toEqual(['r2', 'r1'])
    expect(useTabs().activeId.value).toBe('r2')
  })

  it('restores nothing for another database or empty data', () => {
    expect(restoreTabs({db_path: '/other', ids: ['r1'], active: 'r1'} as never, '/d')).toBe(0)
    expect(restoreTabs({db_path: '/d', ids: [], active: ''} as never, '/d')).toBe(0)
    expect(restoreTabs(undefined, '/d')).toBe(0)
    expect(useTabs().tabs.value).toEqual([])
  })

  it('snapshots only registered tabs', () => {
    open('r1')()
    open('plain')()
    expect(isRestorable('plain')).toBe(false)
    expect(snapshotTabs('/d')).toEqual({db_path: '/d', ids: ['r1'], active: ''})
    useTabs().activate('r1')
    expect(snapshotTabs('/d').active).toBe('r1')
  })
})
