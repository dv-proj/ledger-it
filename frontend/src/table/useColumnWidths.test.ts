import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, h} from 'vue'
import {getColumnWidths, saveColumnWidths} from '@/api/shell'
import {useColumnWidths} from './useColumnWidths'

vi.mock('@/api/shell')

const columns = [
  {key: 'a', defaultWidth: 100, minWidth: 40},
  {key: 'b', defaultWidth: 150, minWidth: 40},
]

const setup = () => {
  let api!: ReturnType<typeof useColumnWidths>
  const w = mount(defineComponent({
    setup() {
      api = useColumnWidths('t', columns)
      return () => h('div')
    },
  }))
  return {api, w}
}
const ptr = (type: string, clientX: number) => window.dispatchEvent(Object.assign(new Event(type), {clientX}))
const down = (api: ReturnType<typeof useColumnWidths>, key: string, x: number) =>
  api.startResize(key, Object.assign(new Event('pointerdown', {cancelable: true}), {clientX: x, button: 0}) as PointerEvent)

describe('useColumnWidths', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.mocked(getColumnWidths).mockResolvedValue({})
  })

  it('uses defaults when nothing is saved or the binding is missing', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue(undefined as never)
    const {api} = setup()
    await flushPromises()
    expect(api.widths.value).toEqual({a: 100, b: 150})
  })

  it('applies saved widths and ignores unknown keys', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({a: 220, gone: 50})
    const {api} = setup()
    await flushPromises()
    expect(api.widths.value).toEqual({a: 220, b: 150})
    expect(saveColumnWidths).not.toHaveBeenCalled()
  })

  it('saves once on drag end, only positive integers', async () => {
    const {api} = setup()
    await flushPromises()
    down(api, 'a', 10)
    ptr('pointermove', 30.4)
    ptr('pointermove', 50)
    expect(api.widths.value.a).toBe(140)
    expect(saveColumnWidths).not.toHaveBeenCalled()
    ptr('pointerup', 50)
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    expect(saveColumnWidths).toHaveBeenCalledWith('t', {a: 140})
  })

  it('does not save when the drag did not change the width and clamps to the minimum', async () => {
    const {api} = setup()
    await flushPromises()
    down(api, 'a', 10)
    ptr('pointerup', 10)
    expect(saveColumnWidths).not.toHaveBeenCalled()
    down(api, 'b', 500)
    ptr('pointermove', 0)
    ptr('pointerup', 0)
    expect(api.widths.value.b).toBe(40)
    expect(saveColumnWidths).toHaveBeenCalledWith('t', {b: 40})
  })

  it('resets a column to its default on double click', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({a: 220})
    const {api} = setup()
    await flushPromises()
    api.resizerProps('a').onDblclick(new MouseEvent('dblclick'))
    expect(api.widths.value.a).toBe(100)
    expect(saveColumnWidths).toHaveBeenCalledWith('t', {a: 100})
  })

  it('fits a column to its widest cell on double click', async () => {
    const {api} = setup()
    await flushPromises()
    const table = document.createElement('table')
    table.innerHTML = '<thead><tr><th>A<span class="h"></span></th><th>B</th></tr></thead>'
      + '<tbody><tr><td>x</td><td>y</td></tr><tr><td>long</td><td>z</td></tr><tr><td colspan="2">empty</td></tr></tbody>'
    const widthsByText: Record<string, number> = {A: 50, x: 30, long: 87, empty: 500}
    for (const cell of Array.from(table.querySelectorAll('th, td'))) {
      Object.defineProperty(cell, 'scrollWidth', {value: widthsByText[cell.textContent ?? ''] ?? 0})
    }
    const handle = table.querySelector('.h')!
    api.fitColumn('a', handle)
    expect(api.widths.value.a).toBe(88)
    expect(saveColumnWidths).toHaveBeenLastCalledWith('t', {a: 88})
  })

  it('stops listening after unmount', async () => {
    const {api, w} = setup()
    await flushPromises()
    down(api, 'a', 0)
    w.unmount()
    ptr('pointermove', 50)
    expect(api.widths.value.a).toBe(100)
  })
})
