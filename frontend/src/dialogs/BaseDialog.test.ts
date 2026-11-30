import {flushPromises, mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {getDialogBounds, saveDialogBounds} from '@/api/shell'
import BaseDialog from './BaseDialog.vue'

vi.mock('@/api/shell')

const saved = {x: 100, y: 80, width: 600, height: 400}

const mountDialog = async (props: Record<string, unknown> = {}) => {
  const w = mount(BaseDialog, {props: {title: 'T', ...props}, slots: {default: '<p>body</p>'}, attachTo: document.body})
  await flushPromises()
  return w
}

// Событие указателя на window: BaseDialog слушает движение и отпускание там
const pointer = (type: string, x: number, y: number) => window.dispatchEvent(new MouseEvent(type, {clientX: x, clientY: y}))
const styleOf = (w: ReturnType<typeof mount>) => (w.find('.dialog').element as HTMLElement).style

describe('BaseDialog', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    window.innerWidth = 1000
    window.innerHeight = 700
  })

  it('moves a content-sized dialog by its title without the resizable option', async () => {
    const w = await mountDialog()
    expect(w.findAll('.grip')).toHaveLength(0)
    expect(w.find('.dialog-title').classes()).toContain('draggable')
    expect(styleOf(w).left).toBe('')
    await w.find('.dialog-title').trigger('pointerdown', {clientX: 0, clientY: 0})
    pointer('pointermove', 30, 20)
    pointer('pointerup', 30, 20)
    await w.vm.$nextTick()
    expect(styleOf(w).left).not.toBe('')
    expect(styleOf(w).width).toBe('')
    expect(styleOf(w).height).toBe('')
    expect(getDialogBounds).not.toHaveBeenCalled()
    expect(saveDialogBounds).not.toHaveBeenCalled()
    w.unmount()
  })

  it('closes on Escape and on the title close button, not on an overlay click', async () => {
    const w = await mountDialog({resizable: true})
    await w.find('.overlay').trigger('keydown', {key: 'Escape'})
    await w.find('.overlay').trigger('mousedown')
    expect(w.emitted('close')).toHaveLength(1)
    await w.find('.dialog-x').trigger('click')
    expect(w.emitted('close')).toHaveLength(2)
    w.unmount()
  })

  it('restores saved bounds clamped to the viewport', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue({x: 800, y: 600, width: 600, height: 400})
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    expect(getDialogBounds).toHaveBeenCalledWith('rates')
    expect(styleOf(w).left).toBe('400px')
    expect(styleOf(w).top).toBe('300px')
    expect(styleOf(w).width).toBe('600px')
    expect(styleOf(w).height).toBe('400px')
    expect(w.find('.overlay').classes()).not.toContain('pending')
    w.unmount()
  })

  it('keeps the default placement when nothing is saved', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(undefined)
    const w = await mountDialog({resizable: true, boundsKey: 'rates', defaultWidth: '700px'})
    expect(styleOf(w).left).toBe('')
    expect(styleOf(w).width).toBe('700px')
    expect(w.find('.overlay').classes()).not.toContain('pending')
    w.unmount()
  })

  it('moves by the title bar and saves the bounds only when the drag ends', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(saved)
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    await w.find('.dialog-title').trigger('pointerdown', {clientX: 200, clientY: 100})
    pointer('pointermove', 250, 130)
    pointer('pointermove', 260, 150)
    await flushPromises()
    expect(styleOf(w).left).toBe('160px')
    expect(styleOf(w).top).toBe('130px')
    expect(saveDialogBounds).not.toHaveBeenCalled()
    pointer('pointerup', 260, 150)
    expect(saveDialogBounds).toHaveBeenCalledTimes(1)
    expect(saveDialogBounds).toHaveBeenCalledWith('rates', {x: 160, y: 130, width: 600, height: 400})
    // после отпускания движение не двигает диалог
    pointer('pointermove', 500, 500)
    await flushPromises()
    expect(styleOf(w).left).toBe('160px')
    w.unmount()
  })

  it('does not drag the dialog out of the viewport', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(saved)
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    await w.find('.dialog-title').trigger('pointerdown', {clientX: 200, clientY: 100})
    pointer('pointermove', -5000, -5000)
    await flushPromises()
    expect(styleOf(w).left).toBe('0px')
    expect(styleOf(w).top).toBe('0px')
    pointer('pointerup', -5000, -5000)
    w.unmount()
  })

  it('resizes by the bottom-right grip with a minimum size and saves at the end', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(saved)
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    await w.find('.grip-se').trigger('pointerdown', {clientX: 700, clientY: 480})
    pointer('pointermove', 740, 500)
    await flushPromises()
    expect(styleOf(w).width).toBe('640px')
    expect(styleOf(w).height).toBe('420px')
    pointer('pointermove', -9000, -9000)
    await flushPromises()
    expect(styleOf(w).width).toBe('320px')
    expect(styleOf(w).height).toBe('160px')
    expect(saveDialogBounds).not.toHaveBeenCalled()
    pointer('pointerup', 0, 0)
    expect(saveDialogBounds).toHaveBeenCalledWith('rates', {x: 100, y: 80, width: 320, height: 160})
    w.unmount()
  })

  it('does not close or save when the drag ends over the overlay', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(saved)
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    await w.find('.dialog-title').trigger('pointerdown', {clientX: 200, clientY: 100})
    pointer('pointermove', 900, 650)
    await w.find('.overlay').trigger('mouseup')
    await w.find('.overlay').trigger('click')
    pointer('pointerup', 900, 650)
    expect(w.emitted('close')).toBeUndefined()
    w.unmount()
  })

  it('does not save bounds without a boundsKey', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue(saved)
    const w = await mountDialog({resizable: true})
    await w.find('.dialog-title').trigger('pointerdown', {clientX: 0, clientY: 0})
    pointer('pointermove', 10, 10)
    pointer('pointerup', 10, 10)
    expect(getDialogBounds).not.toHaveBeenCalled()
    expect(saveDialogBounds).not.toHaveBeenCalled()
    w.unmount()
  })

  it('keeps the dialog inside the viewport when the window shrinks', async () => {
    vi.mocked(getDialogBounds).mockResolvedValue({x: 300, y: 200, width: 600, height: 400})
    const w = await mountDialog({resizable: true, boundsKey: 'rates'})
    window.innerWidth = 700
    window.innerHeight = 500
    window.dispatchEvent(new Event('resize'))
    await flushPromises()
    expect(styleOf(w).left).toBe('100px')
    expect(styleOf(w).top).toBe('100px')
    w.unmount()
  })
})
