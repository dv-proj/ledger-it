import {mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import DateTimeField from './DateTimeField.vue'

const make = (value: string, extra: Record<string, unknown> = {}) => {
  const w = mount(DateTimeField, {
    props: {modelValue: value, 'onUpdate:modelValue': (v: string) => w.setProps({modelValue: v}), ...extra},
    attachTo: document.body,
  })
  return w
}
const popup = () => document.body.querySelector<HTMLElement>('.date-popup')
const input = (w: ReturnType<typeof make>) => w.find('input')
const key = async (w: ReturnType<typeof make>, k: string, init: KeyboardEventInit = {}) => {
  const e = new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true, ...init})
  input(w).element.dispatchEvent(e)
  await w.vm.$nextTick()
  return e
}
const day = (n: string) => [...popup()!.querySelectorAll<HTMLElement>('td.day:not(.other)')].find((d) => d.textContent === n)!
const part = (p: string) => popup()!.querySelector<HTMLInputElement>(`input[data-part="${p}"]`)!

describe('DateTimeField', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    setLanguage('en_US')
  })

  it('keeps typed text and shows the combined placeholder', async () => {
    const w = make('')
    expect(input(w).attributes('placeholder')).toBe('YYYY-MM-DD hh:mm:ss')
    await input(w).setValue('2026-11-25 10:49:23')
    expect(w.props('modelValue')).toBe('2026-11-25 10:49:23')
    w.unmount()
  })

  it('normalizes compact digits to the DB format on blur and on Enter', async () => {
    const w = make('')
    await input(w).setValue('202512261233')
    await input(w).trigger('blur')
    expect(w.props('modelValue')).toBe('2025-12-26 12:33:00')
    await input(w).setValue('20261231')
    await key(w, 'Enter')
    expect(w.props('modelValue')).toBe('2026-12-31')
    await input(w).setValue('garbage')
    await input(w).trigger('blur')
    expect(w.props('modelValue')).toBe('garbage')
    w.unmount()
  })

  it('lets the time inputs of the popup be focused by mouse (mousedown is not prevented)', async () => {
    const w = make('2026-11-25 10:49:23')
    await key(w, 'ArrowDown', {altKey: true})
    const e = new MouseEvent('mousedown', {bubbles: true, cancelable: true})
    part('hours').dispatchEvent(e)
    expect(e.defaultPrevented).toBe(false)
    part('minutes').value = '5'
    part('minutes').dispatchEvent(new Event('change', {bubbles: true}))
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2026-11-25 10:05:23')
    w.unmount()
  })

  it('opens with Alt+Down and closes with Escape only for the popup', async () => {
    const w = make('2026-11-25')
    await key(w, 'ArrowDown', {altKey: true})
    expect(popup()).not.toBeNull()
    expect(popup()!.querySelector('td.selected')!.textContent).toBe('25')
    await key(w, 'Escape')
    expect(popup()).toBeNull()
    w.unmount()
  })

  it('picking a day keeps the typed time, and stays date-only without time', async () => {
    const w = make('2026-11-25 10:49:23')
    await w.find('button.arrow').trigger('click')
    day('3').click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2026-11-03 10:49:23')
    await w.setProps({modelValue: '2026-11-25'})
    await w.find('button.arrow').trigger('click')
    day('4').click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2026-11-04')
    w.unmount()
  })

  it('time inputs update the text', async () => {
    const w = make('2026-11-25')
    await w.find('button.arrow').trigger('click')
    part('hours').value = '7'
    part('hours').dispatchEvent(new Event('change'))
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2026-11-25 07:00:00')
    part('minutes').value = '5'
    part('minutes').dispatchEvent(new Event('change'))
    await w.vm.$nextTick()
    part('seconds').value = '99'
    part('seconds').dispatchEvent(new Event('change'))
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2026-11-25 07:05:59')
    w.unmount()
  })

  it('Now fills the current moment and Clear empties the text', async () => {
    const w = make('')
    await w.find('button.arrow').trigger('click')
    popup()!.querySelector<HTMLElement>('.now-btn')!.click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
    await w.find('button.arrow').trigger('click')
    popup()!.querySelector<HTMLElement>('.clear-btn')!.click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('')
    w.unmount()
  })

  it('marks invalid state and locks the button when readonly', () => {
    const w = make('x', {invalid: true, readonly: true})
    expect(input(w).attributes('aria-invalid')).toBe('true')
    expect(w.find('button.arrow').attributes('disabled')).toBeDefined()
    w.unmount()
  })
})
