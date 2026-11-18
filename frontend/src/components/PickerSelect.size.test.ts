import {flushPromises, mount} from '@vue/test-utils'
import {nextTick} from 'vue'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {getColumnWidths, saveColumnWidths} from '@/api/shell'
import {setLanguage} from '@/i18n'
import PickerSelect from './PickerSelect.vue'
import {resetPickerSizeCache} from './pickerSize'
import {openPicker, popupEl} from './pickerTest'

vi.mock('@/api/shell')

const options = [{value: 'USD', label: 'USD'}, {value: 'EUR', label: 'EUR'}]

function make(stateKey?: string) {
  return mount(PickerSelect, {props: {options, modelValue: '', stateKey}, attachTo: document.body})
}
const fire = (type: string, x: number, y: number) => window.dispatchEvent(new MouseEvent(type, {clientX: x, clientY: y}))

beforeEach(() => {
  setLanguage('en_US')
  vi.resetAllMocks()
  resetPickerSizeCache()
  // Размер окна приложения в jsdom по умолчанию 1024x768
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('PickerSelect popup size', () => {
  it('restores the saved size per key and reads it only once', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({width: 400, height: 300})
    const w = make('currency')
    const field = w.find('button[role=combobox]')
    await openPicker(field)
    await flushPromises()
    expect(getColumnWidths).toHaveBeenCalledWith('picker.currency')
    expect(popupEl()!.style.width).toBe('400px')
    expect(popupEl()!.style.height).toBe('300px')
    await field.trigger('click')
    await openPicker(field)
    expect(popupEl()!.style.width).toBe('400px')
    expect(getColumnWidths).toHaveBeenCalledTimes(1)
    w.unmount()
  })

  it('clamps a saved size to the viewport', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({width: 5000, height: 5000})
    const w = make('item')
    await openPicker(w.find('button[role=combobox]'))
    await flushPromises()
    expect(popupEl()!.style.width).toBe(`${window.innerWidth - 16}px`)
    expect(popupEl()!.style.height).toBe(`${window.innerHeight - 16}px`)
    w.unmount()
  })

  it('saves the size once when the drag ends, with a minimum size', async () => {
    vi.mocked(getColumnWidths).mockResolvedValue({})
    const w = make('unit')
    await openPicker(w.find('button[role=combobox]'))
    await flushPromises()
    const grip = document.body.querySelector('.picker-grip')!
    grip.dispatchEvent(new MouseEvent('pointerdown', {bubbles: true, cancelable: true, clientX: 100, clientY: 100}))
    fire('pointermove', 300, 250)
    fire('pointermove', 0, 0)
    await nextTick()
    expect(saveColumnWidths).not.toHaveBeenCalled()
    expect(popupEl()!.style.width).toBe('260px')
    expect(popupEl()!.style.height).toBe('120px')
    fire('pointerup', 0, 0)
    expect(saveColumnWidths).toHaveBeenCalledTimes(1)
    expect(saveColumnWidths).toHaveBeenCalledWith('picker.unit', {width: 260, height: 120})
    w.unmount()
  })

  it('does not touch the shell without stateKey', async () => {
    const w = make()
    await openPicker(w.find('button[role=combobox]'))
    await flushPromises()
    const grip = document.body.querySelector('.picker-grip')!
    grip.dispatchEvent(new MouseEvent('pointerdown', {bubbles: true, cancelable: true, clientX: 100, clientY: 100}))
    fire('pointermove', 300, 250)
    fire('pointerup', 300, 250)
    expect(getColumnWidths).not.toHaveBeenCalled()
    expect(saveColumnWidths).not.toHaveBeenCalled()
    w.unmount()
  })
})
