import {mount} from '@vue/test-utils'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {defineComponent, nextTick, ref} from 'vue'
import BaseDialog from '@/dialogs/BaseDialog.vue'
import {setLanguage} from '@/i18n'
import PickerSelect, {type PickerOption, type PickerSource} from './PickerSelect.vue'
import {pickerLabel, pickerOptions, popupEl} from './pickerTest'

vi.mock('@/api/shell')

const options: PickerOption[] = [
  {value: 'USD', label: 'USD', detail: 'US Dollar'},
  {value: 'EUR', label: 'EUR', detail: 'Euro'},
  {value: 'UZS', label: 'UZS', detail: 'Сум', disabled: true},
  {value: 'RUB', label: 'RUB', detail: 'Рубль'},
]

type Props = {modelValue?: string; options?: PickerOption[]; sources?: PickerSource[]; onOpen?: () => void; onSelect?: (o: PickerOption) => void; emptyLabel?: string; browsable?: boolean; addable?: boolean; disabled?: boolean; placeholder?: string}

function make(props: Props = {}) {
  const w = mount(PickerSelect, {
    props: {options, modelValue: '', 'onUpdate:modelValue': (v: string) => w.setProps({modelValue: v}), ...props},
    attachTo: document.body,
  })
  return w
}
const filterInput = (): HTMLInputElement => document.body.querySelector<HTMLInputElement>('.picker-popup input')!
const key = async (el: Element, k: string, init: KeyboardEventInit = {}): Promise<KeyboardEvent> => {
  const e = new KeyboardEvent('keydown', {key: k, bubbles: true, cancelable: true, ...init})
  el.dispatchEvent(e)
  await nextTick()
  return e
}

beforeEach(() => setLanguage('en_US'))
afterEach(() => {
  document.body.innerHTML = ''
})

describe('PickerSelect', () => {
  it('shows the label of the current option with an arrow and a closed popup', () => {
    const w = make({modelValue: 'EUR'})
    const field = w.find('button[role=combobox]')
    expect(pickerLabel(field)).toBe('EUR')
    expect(field.text()).toBe('EUREuro')
    expect(field.attributes('aria-expanded')).toBe('false')
    expect(field.find('svg').exists()).toBe(true)
    expect(popupEl()).toBeNull()
    w.unmount()
  })

  it('shows the placeholder or the empty label when nothing is chosen', () => {
    const a = make({placeholder: 'required'})
    expect(a.find('.picker-text').text()).toBe('required')
    a.unmount()
    const b = make({emptyLabel: '— none —'})
    expect(pickerLabel(b.find('button'))).toBe('— none —')
    b.unmount()
  })

  it('can be disabled', async () => {
    const w = make({disabled: true})
    await w.find('button').trigger('click')
    expect(popupEl()).toBeNull()
    expect(w.find('button').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('opens on click into the body with the filter focused and the roles set', async () => {
    const w = make({modelValue: 'EUR'})
    await w.find('button').trigger('click')
    await nextTick()
    const popup = popupEl()!
    expect(popup.parentElement).toBe(document.body)
    expect(w.find('.picker-popup').exists()).toBe(false)
    expect(document.activeElement).toBe(filterInput())
    expect(w.find('button').attributes('aria-expanded')).toBe('true')
    const list = popup.querySelector('[role=listbox]')!
    expect(w.find('button').attributes('aria-controls')).toBe(list.id)
    expect(popup.querySelectorAll('[role=option]')).toHaveLength(4)
    expect(popup.querySelector('[aria-selected=true]')!.textContent).toContain('EUR')
    // активный вариант - выбранный; на него указывает поле фильтра
    expect(filterInput().getAttribute('aria-activedescendant')).toBe(popup.querySelectorAll('[role=option]')[1]!.id)
    w.unmount()
  })

  it.each(['Enter', ' ', 'ArrowDown', 'ArrowUp'])('opens with the %s key on the field', async (k) => {
    const w = make()
    const e = await key(w.find('button').element, k)
    expect(e.defaultPrevented).toBe(true)
    expect(popupEl()).not.toBeNull()
    w.unmount()
  })

  it('puts the filter and the "..." button in the same top row, above the list, and shows "..." only when browsable', async () => {
    const w = make({browsable: true})
    await w.find('button').trigger('click')
    const popup = popupEl()!
    const top = popup.querySelector('.picker-top')!
    expect(top.querySelector('input')).not.toBeNull()
    const browse = top.querySelector('button.picker-browse')!
    expect(browse.getAttribute('aria-label')).toBe('Open the catalog window to pick (create, edit)...')
    expect(top.nextElementSibling!.getAttribute('role')).toBe('listbox')
    w.unmount()
    const plain = make()
    await plain.find('button').trigger('click')
    expect(popupEl()!.querySelector('.picker-browse')).toBeNull()
    plain.unmount()
  })

  it('filters by the label and the detail, case-insensitively and with Unicode', async () => {
    const w = make()
    await w.find('button').trigger('click')
    const input = filterInput()
    input.value = 'euro'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(pickerOptions()).toEqual(['EUREuro'])
    input.value = 'РУБ'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(pickerOptions()).toEqual(['RUBРубль'])
    input.value = 'nothing'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(pickerOptions()).toEqual([])
    expect(popupEl()!.querySelector('.none')!.textContent).toBe('Nothing found')
    w.unmount()
  })

  it('offers the empty option first, only without a filter, and picks it as an empty value', async () => {
    const w = make({modelValue: 'USD', emptyLabel: '— all —'})
    await w.find('button').trigger('click')
    expect(pickerOptions()[0]).toBe('— all —')
    const input = filterInput()
    input.value = 'eur'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    expect(pickerOptions()).toEqual(['EUREuro'])
    input.value = ''
    input.dispatchEvent(new Event('input'))
    await nextTick()
    ;(popupEl()!.querySelector('[role=option]') as HTMLElement).click()
    await nextTick()
    expect(w.props('modelValue')).toBe('')
    expect(popupEl()).toBeNull()
    w.unmount()
  })

  it('indents tree options by level', async () => {
    const w = make({options: [{value: '1', label: 'A'}, {value: '2', label: 'A1', level: 1}, {value: '3', label: 'A1a', level: 2}]})
    await w.find('button').trigger('click')
    const padding = [...popupEl()!.querySelectorAll<HTMLElement>('[role=option]')].map((e) => e.style.paddingLeft)
    expect(padding).toEqual(['', '22px', '36px'])
    w.unmount()
  })

  it('moves with Up/Down skipping disabled options, picks with Enter and returns focus to the field', async () => {
    const w = make({modelValue: 'EUR'})
    await w.find('button').trigger('click')
    const input = filterInput()
    await key(input, 'ArrowDown')
    // UZS отключен: активным становится RUB
    expect(input.getAttribute('aria-activedescendant')).toBe(popupEl()!.querySelectorAll('[role=option]')[3]!.id)
    await key(input, 'ArrowDown')
    expect(input.getAttribute('aria-activedescendant')).toBe(popupEl()!.querySelectorAll('[role=option]')[3]!.id)
    await key(input, 'ArrowUp')
    await key(input, 'ArrowUp')
    await key(input, 'ArrowUp')
    expect(input.getAttribute('aria-activedescendant')).toBe(popupEl()!.querySelectorAll('[role=option]')[0]!.id)
    const e = await key(input, 'Enter')
    expect(e.defaultPrevented).toBe(true)
    expect(w.props('modelValue')).toBe('USD')
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(w.find('button').element)
    w.unmount()
  })

  it('does not pick a disabled option by click', async () => {
    const w = make()
    await w.find('button').trigger('click')
    ;(popupEl()!.querySelectorAll('[role=option]')[2] as HTMLElement).click()
    await nextTick()
    expect(w.props('modelValue')).toBe('')
    expect(popupEl()).not.toBeNull()
    w.unmount()
  })

  it('picks the first match with Enter after filtering', async () => {
    const w = make()
    await w.find('button').trigger('click')
    const input = filterInput()
    input.value = 'eu'
    input.dispatchEvent(new Event('input'))
    await nextTick()
    await key(input, 'Enter')
    expect(w.props('modelValue')).toBe('EUR')
    w.unmount()
  })

  it('closes only the popup on Escape without leaking the event', async () => {
    const w = make({modelValue: 'USD'})
    await w.find('button').trigger('click')
    const seen: string[] = []
    const spy = (e: KeyboardEvent): void => void seen.push(e.key)
    document.body.addEventListener('keydown', spy)
    await key(filterInput(), 'Escape')
    document.body.removeEventListener('keydown', spy)
    expect(popupEl()).toBeNull()
    expect(seen).toEqual([])
    expect(w.props('modelValue')).toBe('USD')
    expect(document.activeElement).toBe(w.find('button').element)
    w.unmount()
  })

  it('closes on Tab keeping the focus on the field, and when the focus leaves', async () => {
    const w = make()
    await w.find('button').trigger('click')
    await key(filterInput(), 'Tab')
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(w.find('button').element)
    await w.find('button').trigger('click')
    await nextTick()
    filterInput().dispatchEvent(new FocusEvent('focusout', {bubbles: true, relatedTarget: document.body}))
    await nextTick()
    expect(popupEl()).toBeNull()
    w.unmount()
  })

  it('moves Tab from the filter to the "..." button and back with Shift+Tab', async () => {
    const w = make({browsable: true})
    await w.find('button').trigger('click')
    await key(filterInput(), 'Tab')
    const browse = document.body.querySelector<HTMLButtonElement>('[data-test="picker-browse"]')!
    expect(popupEl()).not.toBeNull()
    expect(document.activeElement).toBe(browse)
    browse.dispatchEvent(new KeyboardEvent('keydown', {key: 'Tab', shiftKey: true, bubbles: true, cancelable: true}))
    await nextTick()
    expect(document.activeElement).toBe(filterInput())
    await key(filterInput(), 'Tab')
    await key(browse, 'Tab')
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(w.find('button').element)
    w.unmount()
  })

  it('emits browse from the "..." button, closes the popup and keeps the focus on the field', async () => {
    const w = make({browsable: true})
    await w.find('button').trigger('click')
    ;(popupEl()!.querySelector('.picker-browse') as HTMLElement).click()
    await nextTick()
    expect(w.emitted('browse')).toHaveLength(1)
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(w.find('button').element)
    w.unmount()
  })

  it('shows "+" only when addable, next to "..." in the top row', async () => {
    const w = make({addable: true})
    await w.find('button').trigger('click')
    expect(popupEl()!.querySelector('.picker-top .picker-add')!.getAttribute('aria-label')).toBe('Create new...')
    expect(popupEl()!.querySelector('.picker-browse')).toBeNull()
    w.unmount()
    const both = make({addable: true, browsable: true})
    await both.find('button').trigger('click')
    expect(popupEl()!.querySelectorAll('.picker-top button')).toHaveLength(2)
    both.unmount()
    const plain = make()
    await plain.find('button').trigger('click')
    expect(popupEl()!.querySelector('.picker-add')).toBeNull()
    plain.unmount()
  })

  it('emits add from the "+" button, closes the popup and keeps the focus on the field', async () => {
    const w = make({addable: true})
    await w.find('button').trigger('click')
    ;(popupEl()!.querySelector('.picker-add') as HTMLElement).click()
    await nextTick()
    expect(w.emitted('add')).toHaveLength(1)
    expect(popupEl()).toBeNull()
    expect(document.activeElement).toBe(w.find('button').element)
    w.unmount()
  })

  it('passes attributes and the invalid state to the field', () => {
    const w = mount(PickerSelect, {props: {options, modelValue: '', invalid: true, describedBy: 'err', id: 'f1'}, attrs: {'data-test': 'x', title: 'hint'}})
    const b = w.find('button')
    expect(b.attributes('aria-invalid')).toBe('true')
    expect(b.attributes('aria-describedby')).toBe('err')
    expect([b.attributes('id'), b.attributes('data-test'), b.attributes('title')]).toEqual(['f1', 'x', 'hint'])
    expect(w.find('[data-test=x]').element).toBe(b.element)
  })

  describe('inside BaseDialog', () => {
    const Host = defineComponent({
      components: {BaseDialog, PickerSelect},
      props: {onClose: {type: Function, default: undefined}, onSubmit: {type: Function, default: undefined}},
      setup() {
        const value = ref('')
        return {value, options}
      },
      template: '<BaseDialog title="t" submit-on-ctrl-enter @close="onClose?.()" @submit="onSubmit?.()"><PickerSelect v-model="value" :options="options"/></BaseDialog>',
    })

    it('Escape and Ctrl+Enter in the filter neither close nor submit the dialog while the popup is open (Escape closes only the popup)', async () => {
      let closed = 0
      let submitted = 0
      const w = mount(Host, {props: {onClose: () => closed++, onSubmit: () => submitted++}, attachTo: document.body})
      await w.find('button[role=combobox]').trigger('click')
      await nextTick()
      await key(filterInput(), 'Enter', {ctrlKey: true})
      expect([closed, submitted]).toEqual([0, 0])
      expect(popupEl()).not.toBeNull()
      await key(filterInput(), 'Escape')
      expect([closed, submitted]).toEqual([0, 0])
      expect(popupEl()).toBeNull()
      // со снова закрытым окном Escape на поле закрывает диалог
      await key(w.find('button[role=combobox]').element, 'Escape')
      expect(closed).toBe(1)
      w.unmount()
    })
  })
})

describe('PickerSelect type-ahead', () => {
  it('opens the popup with the typed character as filter and focuses the filter input', async () => {
    const w = make()
    const field = w.find('button[role=combobox]')
    const e = await key(field.element, 'e')
    expect(e.defaultPrevented).toBe(true)
    expect(field.attributes('aria-expanded')).toBe('true')
    expect(filterInput().value).toBe('e')
    expect(document.activeElement).toBe(filterInput())
    expect(filterInput().selectionStart).toBe(1)
    expect(pickerOptions()).toEqual(['EUREuro'])
    w.unmount()
  })

  it('ignores ctrl/alt/meta combinations, composition, special keys and a disabled field', async () => {
    const w = make()
    const field = w.find('button[role=combobox]')
    await key(field.element, 'a', {ctrlKey: true})
    await key(field.element, 'a', {altKey: true})
    await key(field.element, 'a', {metaKey: true})
    await key(field.element, 'a', {isComposing: true})
    await key(field.element, 'Tab')
    await key(field.element, 'F5')
    await key(field.element, 'Escape')
    expect(field.attributes('aria-expanded')).toBe('false')
    await w.setProps({disabled: true})
    await key(field.element, 'a')
    expect(popupEl()).toBeNull()
    w.unmount()
  })
})

describe('PickerSelect sources mode', () => {
  const stocks: PickerOption[] = [
    {value: 'a', label: 'Apple', detail: '5 kg', key: 'a:1', meta: '1'},
    {value: 'a', label: 'Apple', detail: '2 kg', key: 'a:2', meta: '2'},
  ]
  const catalog: PickerOption[] = [{value: 'a', label: 'Apple'}, {value: 'b', label: 'Banana'}]
  const sources: PickerSource[] = [{id: 'stocks', label: 'In stock', options: stocks}, {id: 'catalog', label: 'Catalog', options: catalog}]
  const tab = (id: string): HTMLButtonElement => document.body.querySelector<HTMLButtonElement>(`[data-test=picker-source-${id}]`)!
  const values = (): string[] => [...document.body.querySelectorAll('.picker-popup li[role=option]')].map((e) => (e.textContent ?? '').trim())

  it('shows tabs with the first source active and tells the host when the popup opens', async () => {
    const onOpen = vi.fn()
    const w = make({options: catalog, sources, onOpen})
    expect(document.body.querySelector('.picker-sources')).toBeNull()
    await w.find('button').trigger('click')
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect([...document.body.querySelectorAll('[role=tab]')].map((t) => t.textContent)).toEqual(['In stock', 'Catalog'])
    expect(tab('stocks').getAttribute('aria-selected')).toBe('true')
    // одна и та же номенклатура на разных счетах - разные строки
    expect(values()).toEqual(['Apple5 kg', 'Apple2 kg'])
    w.unmount()
  })

  it('switches sources by click and Alt+Arrow keys, filters inside the active source', async () => {
    const w = make({options: catalog, sources})
    await w.find('button').trigger('click')
    tab('catalog').click()
    await nextTick()
    expect(tab('catalog').getAttribute('aria-selected')).toBe('true')
    expect(values()).toEqual(['Apple', 'Banana'])
    await key(filterInput(), 'ArrowLeft', {altKey: true})
    expect(values()).toEqual(['Apple5 kg', 'Apple2 kg'])
    await key(filterInput(), 'ArrowRight', {altKey: true})
    expect(values()).toEqual(['Apple', 'Banana'])
    filterInput().value = 'ban'
    filterInput().dispatchEvent(new Event('input'))
    await nextTick()
    expect(values()).toEqual(['Banana'])
    w.unmount()
  })

  it('emits select with the chosen option (and its meta) before the model update; the label is found in any source', async () => {
    const order: string[] = []
    const onSelect = (o: PickerOption): void => void order.push(`select:${o.meta}`)
    const w = make({options: [], sources, onSelect, 'onUpdate:modelValue': (v: string) => {
      order.push(`model:${v}`)
      void w.setProps({modelValue: v})
    }} as Props)
    await w.find('button').trigger('click')
    ;(document.body.querySelectorAll('.picker-popup li[role=option]')[1] as HTMLElement).click()
    await nextTick()
    expect(order).toEqual(['select:2', 'model:a'])
    expect(pickerLabel(w.find('button'))).toBe('Apple')
    w.unmount()
  })
})
