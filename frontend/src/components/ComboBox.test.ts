import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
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
    expect(wrapper.find('ul').isVisible()).toBe(false)
    wrapper.unmount()
  })

  it('opens the list with the arrow and picks an option', async () => {
    wrapper = make()
    await wrapper.find('button.arrow').trigger('click')
    expect(wrapper.find('ul').isVisible()).toBe(true)
    expect(wrapper.findAll('li')).toHaveLength(2)
    await wrapper.findAll('li')[1]!.trigger('mousedown')
    expect(wrapper.find('input').element.value).toBe('EUR')
    expect(wrapper.find('ul').isVisible()).toBe(false)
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
    expect(wrapper.find('ul').isVisible()).toBe(false)
    expect(seen).toEqual([])
    wrapper.unmount()
  })

  it('disables the arrow without options', () => {
    const w = mount(ComboBox, {props: {options: [], modelValue: ''}})
    expect(w.find('button.arrow').attributes('disabled')).toBeDefined()
  })
})
