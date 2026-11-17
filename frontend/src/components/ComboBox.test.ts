import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
import {nextTick} from 'vue'
import ComboBox from './ComboBox.vue'

const options = [{value: 'USD', label: 'US Dollar'}, {value: 'EUR', label: 'Euro'}]

function make(value = '') {
  return mount(ComboBox, {
    props: {options, modelValue: value, 'onUpdate:modelValue': (v: string) => wrapper.setProps({modelValue: v})},
    attachTo: document.body,
  })
}
let wrapper: ReturnType<typeof make>

describe('ComboBox', () => {
  it('has a visible arrow button and a closed list', () => {
    wrapper = make()
    expect(wrapper.find('button.arrow').exists()).toBe(true)
    expect(document.body.querySelector('ul.combo-list')).toBeNull()
    wrapper.unmount()
  })

  it('can be disabled and shows a placeholder', () => {
    const w = mount(ComboBox, {props: {options, modelValue: '', disabled: true, placeholder: 'required'}})
    expect(w.find('input').attributes('disabled')).toBeDefined()
    expect(w.find('input').attributes('placeholder')).toBe('required')
    expect(w.find('button.arrow').attributes('disabled')).toBeDefined()
    w.unmount()
  })

  it('opens the list with the arrow and picks an option', async () => {
    wrapper = make()
    await wrapper.find('button.arrow').trigger('click')
    // список выводится в body, а не внутри поля: его не обрезают границы диалога
    expect(wrapper.find('ul').exists()).toBe(false)
    const items = document.body.querySelectorAll('ul.combo-list li')
    expect(items).toHaveLength(2)
    items[1]!.dispatchEvent(new MouseEvent('mousedown', {bubbles: true, cancelable: true}))
    await nextTick()
    expect(wrapper.find('input').element.value).toBe('EUR')
    expect(document.body.querySelector('ul.combo-list')).toBeNull()
    wrapper.unmount()
  })

  it('allows a custom value', async () => {
    wrapper = make()
    await wrapper.find('input').setValue('XYZ')
    expect(wrapper.props('modelValue')).toBe('XYZ')
    wrapper.unmount()
  })

  it('navigates with the keyboard and closes on Escape without leaking the event', async () => {
    wrapper = make()
    const input = wrapper.find('input')
    await input.trigger('keydown', {key: 'ArrowDown'})
    await input.trigger('keydown', {key: 'Enter'})
    expect(wrapper.props('modelValue')).toBe('USD')
    await input.trigger('keydown', {key: 'ArrowDown'})
    const seen: string[] = []
    document.body.addEventListener('keydown', (e) => seen.push(e.key), {once: true})
    await input.trigger('keydown', {key: 'Escape'})
    expect(document.body.querySelector('ul.combo-list')).toBeNull()
    expect(seen).toEqual([])
    wrapper.unmount()
  })

  it('disables the arrow without options', () => {
    const w = mount(ComboBox, {props: {options: [], modelValue: ''}})
    expect(w.find('button.arrow').attributes('disabled')).toBeDefined()
  })
})
