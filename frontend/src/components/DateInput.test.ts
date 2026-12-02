import {mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import DateInput from './DateInput.vue'
import TimeInput from './TimeInput.vue'

// Формат по умолчанию в хранилище оболочки: проверяем через размещение поля
const make = (value: string, extra: Record<string, unknown> = {}) => {
  const w = mount(DateInput, {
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

describe('DateInput', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    setLanguage('en_US')
  })

  it('keeps typed text in the v-model', async () => {
    const w = make('')
    await input(w).setValue('2024-03-05')
    expect(w.props('modelValue')).toBe('2024-03-05')
    w.unmount()
  })

  it('passes partially typed text to the model only after typing is finished', async () => {
    const w = make('', {deferred: true})
    const type = async (value: string) => {
      input(w).element.value = value
      await input(w).trigger('input')
    }
    for (const partial of ['2', '20', '2024-03', '2024-03-']) {
      await type(partial)
      expect(w.props('modelValue')).toBe('')
    }
    await type('2024-03-05')
    expect(w.props('modelValue')).toBe('2024-03-05')
    await type('7')
    expect(w.props('modelValue')).toBe('2024-03-05')
    await key(w, 'Enter')
    expect(w.props('modelValue')).toMatch(/^\d{4}-\d{2}-07$/)
    w.unmount()
  })

  it('marks invalid state and supports readonly', () => {
    const w = make('x', {invalid: true, readonly: true})
    expect(input(w).attributes('aria-invalid')).toBe('true')
    expect(input(w).attributes('readonly')).toBeDefined()
    expect(w.find('button.arrow').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('opens with the arrow and picks a day, keeping the DB format', async () => {
    const w = make('2024-03-05')
    await w.find('button.arrow').trigger('click')
    expect(popup()).not.toBeNull()
    expect(popup()!.querySelector('td.selected')!.textContent).toBe('5')
    const day = [...popup()!.querySelectorAll<HTMLElement>('td.day:not(.other)')].find((d) => d.textContent === '17')!
    day.click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('2024-03-17')
    expect(popup()).toBeNull()
    w.unmount()
  })

  it('opens with Alt+Down and navigates with arrows, Enter picks', async () => {
    const w = make('2024-03-31')
    await key(w, 'ArrowDown', {altKey: true})
    expect(popup()).not.toBeNull()
    await key(w, 'ArrowRight')
    await key(w, 'Enter')
    expect(w.props('modelValue')).toBe('2024-04-01')
    w.unmount()
  })

  it('PageDown clamps the day to the end of the next month', async () => {
    const w = make('2024-01-31')
    await key(w, 'ArrowDown', {altKey: true})
    await key(w, 'PageDown')
    await key(w, 'Enter')
    expect(w.props('modelValue')).toBe('2024-02-29')
    w.unmount()
  })

  it('Escape closes only the popup and stops propagation', async () => {
    const w = make('2024-03-05')
    await key(w, 'ArrowDown', {altKey: true})
    await key(w, 'Escape')
    expect(popup()).toBeNull()
    // событие не должно дойти до родителя (диалога)
    let reached = false
    await key(w, 'ArrowDown', {altKey: true})
    document.body.addEventListener('keydown', () => (reached = true), {once: true})
    await key(w, 'Escape')
    expect(reached).toBe(false)
    w.unmount()
  })

  it('Tab closes the popup', async () => {
    const w = make('')
    await key(w, 'ArrowDown', {altKey: true})
    await key(w, 'Tab')
    expect(popup()).toBeNull()
    w.unmount()
  })

  it('closes on outside click', async () => {
    const w = make('')
    await w.find('button.arrow').trigger('click')
    document.body.dispatchEvent(new Event('pointerdown', {bubbles: true}))
    await w.vm.$nextTick()
    expect(popup()).toBeNull()
    w.unmount()
  })

  it('shows Clear only when clearable and clears the text', async () => {
    const w = make('2024-03-05')
    await w.find('button.arrow').trigger('click')
    expect(popup()!.querySelector('.clear-btn')).toBeNull()
    w.unmount()
    const c = make('2024-03-05', {clearable: true})
    await c.find('button.arrow').trigger('click')
    popup()!.querySelector<HTMLElement>('.clear-btn')!.click()
    await c.vm.$nextTick()
    expect(c.props('modelValue')).toBe('')
    c.unmount()
  })

  it('Today picks the current date', async () => {
    const w = make('')
    await w.find('button.arrow').trigger('click')
    popup()!.querySelector<HTMLElement>('.today-btn')!.click()
    await w.vm.$nextTick()
    const n = new Date()
    const p = (v: number) => String(v).padStart(2, '0')
    expect(w.props('modelValue')).toBe(`${n.getFullYear()}-${p(n.getMonth() + 1)}-${p(n.getDate())}`)
    w.unmount()
  })

  it('shows month names in the UI language', async () => {
    setLanguage('ru_RU')
    const w = make('2024-03-05')
    await w.find('button.arrow').trigger('click')
    expect(popup()!.querySelector('select.month')!.textContent).toMatch(/январ/i)
    w.unmount()
  })
})

describe('TimeInput', () => {
  const makeTime = (value: string) => {
    const w = mount(TimeInput, {
      props: {modelValue: value, 'onUpdate:modelValue': (v: string) => w.setProps({modelValue: v})},
      attachTo: document.body,
    })
    return w
  }
  const tpopup = () => document.body.querySelector<HTMLElement>('.time-popup')
  const item = (col: number, n: number) => tpopup()!.querySelectorAll('ul.col')[col]!.querySelectorAll<HTMLElement>('li')[n]!

  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('keeps typed text in the v-model', async () => {
    const w = makeTime('')
    await w.find('input').setValue('09:30')
    expect(w.props('modelValue')).toBe('09:30')
    w.unmount()
  })

  it('picks hours and minutes keeping the other part', async () => {
    const w = makeTime('10:20:00')
    await w.find('button.arrow').trigger('click')
    expect(tpopup()!.querySelectorAll('ul.col')).toHaveLength(3)
    expect(item(0, 10).classList.contains('selected')).toBe(true)
    item(0, 5).click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('05:20:00')
    item(1, 7).click()
    await w.vm.$nextTick()
    expect(w.props('modelValue')).toBe('05:07:00')
    w.unmount()
  })

  it('Escape closes only the popup', async () => {
    const w = makeTime('10:20:00')
    await w.find('button.arrow').trigger('click')
    let reached = false
    document.body.addEventListener('keydown', () => (reached = true), {once: true})
    w.find('input').element.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}))
    await w.vm.$nextTick()
    expect(tpopup()).toBeNull()
    expect(reached).toBe(false)
    w.unmount()
  })
})
