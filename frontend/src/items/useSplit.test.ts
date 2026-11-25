import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, h, ref} from 'vue'
import {getColumnWidths, saveColumnWidths} from '@/api/shell'
import {clampSplit, SPLIT_TABLE, useSplit, VSPLIT_KEY, VSPLIT_MIN_PANE, VSPLIT_TABLE} from './useSplit'

vi.mock('@/api/shell')

const Host = defineComponent({
  setup() {
    const container = ref<HTMLElement | null>(null)
    const pane = ref<HTMLElement | null>(null)
    const split = useSplit(container, pane, 8)
    return () => h('div', {ref: container}, [
      h('section', {ref: pane, style: split.leftStyle.value}),
      h('div', {class: 'handle', tabindex: 0, onPointerdown: split.onPointerdown, onKeydown: split.onKeydown}),
    ])
  },
})
// Вертикальное разделение: размер верхней части, своя запись в хранилище, стрелки вверх/вниз
const VHost = defineComponent({
  setup() {
    const container = ref<HTMLElement | null>(null)
    const pane = ref<HTMLElement | null>(null)
    const split = useSplit(container, pane, 8, {axis: 'y', table: VSPLIT_TABLE, key: VSPLIT_KEY, min: VSPLIT_MIN_PANE})
    return () => h('div', {ref: container}, [
      h('section', {ref: pane, style: split.leftStyle.value}),
      h('div', {class: 'handle', tabindex: 0, onPointerdown: split.onPointerdown, onKeydown: split.onKeydown}),
    ])
  },
})
const fireY = (type: string, y: number) => window.dispatchEvent(new MouseEvent(type, {clientY: y}))
const fire = (type: string, x: number) => window.dispatchEvent(Object.assign(new MouseEvent(type, {clientX: x}), {}))

describe('clampSplit', () => {
  it('keeps both panes at least min wide', () => {
    expect(clampSplit(50, 1000, 8)).toBe(160)
    expect(clampSplit(900, 1000, 8)).toBe(1000 - 8 - 160)
    expect(clampSplit(400, 1000, 8)).toBe(400)
    expect(clampSplit(400, 200, 8)).toBe(160)
  })
})

describe('useSplit', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('restores the saved width on open', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({left: 320})
    const w = mount(Host)
    await flushPromises()
    expect(w.find('section').attributes('style')).toContain('flex: 0 0 320px')
    w.unmount()
  })

  it('keeps the default width when nothing is saved', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({})
    const w = mount(Host)
    await flushPromises()
    expect(w.find('section').attributes('style')).toBeUndefined()
    w.unmount()
  })

  it('saves the width once, when the drag ends', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({left: 300})
    const w = mount(Host, {attachTo: document.body})
    await flushPromises()
    await w.find('.handle').trigger('pointerdown', {clientX: 100, button: 0})
    fire('pointermove', 150)
    fire('pointermove', 200)
    await flushPromises()
    expect(saveColumnWidths).not.toHaveBeenCalled()
    fire('pointerup', 200)
    await flushPromises()
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    expect(saveColumnWidths).toHaveBeenCalledWith(SPLIT_TABLE, {left: 400})
    expect(w.find('section').attributes('style')).toContain('400px')
    w.unmount()
  })

  it('does not save when the handle was only clicked', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({left: 300})
    const w = mount(Host, {attachTo: document.body})
    await flushPromises()
    await w.find('.handle').trigger('pointerdown', {clientX: 100, button: 0})
    fire('pointerup', 100)
    expect(saveColumnWidths).not.toHaveBeenCalled()
    w.unmount()
  })

  it('moves with the arrow keys and respects the minimum', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({left: 170})
    const w = mount(Host)
    await flushPromises()
    await w.find('.handle').trigger('keydown', {key: 'ArrowLeft'})
    expect(saveColumnWidths).toHaveBeenLastCalledWith(SPLIT_TABLE, {left: 160})
    await w.find('.handle').trigger('keydown', {key: 'ArrowRight'})
    expect(saveColumnWidths).toHaveBeenLastCalledWith(SPLIT_TABLE, {left: 176})
    w.unmount()
  })
})

describe('useSplit (vertical)', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('restores the saved height of the top part from its own storage key', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({top: 260})
    const w = mount(VHost)
    await flushPromises()
    expect(getColumnWidths).toHaveBeenCalledWith(VSPLIT_TABLE)
    expect(w.find('section').attributes('style')).toContain('flex: 0 0 260px')
    w.unmount()
  })

  it('saves the height when the drag along the Y axis ends', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({top: 300})
    const w = mount(VHost, {attachTo: document.body})
    await flushPromises()
    await w.find('.handle').trigger('pointerdown', {clientY: 100, button: 0})
    fireY('pointermove', 180)
    await flushPromises()
    expect(saveColumnWidths).not.toHaveBeenCalled()
    fireY('pointerup', 180)
    await flushPromises()
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    expect(saveColumnWidths).toHaveBeenCalledWith(VSPLIT_TABLE, {top: 380})
    w.unmount()
  })

  it('moves with the up and down arrows, respects the minimum and ignores left and right', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({top: 130})
    const w = mount(VHost)
    await flushPromises()
    await w.find('.handle').trigger('keydown', {key: 'ArrowLeft'})
    expect(saveColumnWidths).not.toHaveBeenCalled()
    await w.find('.handle').trigger('keydown', {key: 'ArrowUp'})
    expect(saveColumnWidths).toHaveBeenLastCalledWith(VSPLIT_TABLE, {top: VSPLIT_MIN_PANE})
    await w.find('.handle').trigger('keydown', {key: 'ArrowDown'})
    expect(saveColumnWidths).toHaveBeenLastCalledWith(VSPLIT_TABLE, {top: VSPLIT_MIN_PANE + 16})
    w.unmount()
  })
})
