import {mount, type VueWrapper} from '@vue/test-utils'
import {afterEach, describe, expect, it, vi} from 'vitest'
import {nextTick} from 'vue'
import MenuBar from './MenuBar.vue'
import type {MenuNode} from './types'

const action = vi.fn()
const about = vi.fn()

const items: MenuNode[] = [
  {
    id: 'file', label: 'File', children: [
      {id: 'open', label: 'Open', run: action},
      {id: 'off', label: 'Off', enabled: false, run: action},
      {id: 'sep', separator: true},
      {id: 'settings', label: 'Settings', children: [
        {id: 'deep', label: 'Deep', run: action},
        {id: 'chk', label: 'Check', kind: 'checkbox', checked: true, run: action},
        {id: 'chk0', label: 'Unchecked', kind: 'checkbox', checked: false, run: action},
        {id: 'rad', label: 'Radio', checked: true, run: action},
      ]},
    ],
  },
  {id: 'about', label: 'About', run: about},
]

let wrapper: VueWrapper
const mountBar = (nodes: MenuNode[] = items) => (wrapper = mount(MenuBar, {props: {items: nodes}, attachTo: document.body}))
const byText = (text: string) => wrapper.findAll('[role^="menuitem"]').find((w) => w.text().includes(text))!

afterEach(() => {
  wrapper.unmount()
  vi.clearAllMocks()
})

describe('MenuBar', () => {
  it('открывается по клику и раскрывает вложенное меню', async () => {
    mountBar()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    await byText('File').trigger('click')
    expect(byText('File').attributes('aria-expanded')).toBe('true')
    await byText('Settings').trigger('mouseenter')
    expect(byText('Deep')).toBeTruthy()
  })

  it('клик по пункту запускает действие и закрывает меню', async () => {
    mountBar()
    await byText('File').trigger('click')
    await byText('Open').trigger('click')
    expect(action).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('недоступный пункт ничего не делает', async () => {
    mountBar()
    await byText('File').trigger('click')
    await byText('Off').trigger('click')
    expect(action).not.toHaveBeenCalled()
    expect(byText('Off').attributes('aria-disabled')).toBe('true')
    expect(wrapper.find('[role="menu"]').exists()).toBe(true)
  })

  it('checkbox and radio items expose proper roles and aria-checked', async () => {
    mountBar()
    await byText('File').trigger('click')
    await byText('Settings').trigger('click')
    expect(byText('Check').attributes('role')).toBe('menuitemcheckbox')
    expect(byText('Check').attributes('aria-checked')).toBe('true')
    expect(byText('Unchecked').attributes('aria-checked')).toBe('false')
    expect(byText('Radio').attributes('role')).toBe('menuitemradio')
    expect(byText('Deep').attributes('role')).toBe('menuitem')
    expect(byText('Deep').attributes('aria-checked')).toBeUndefined()
  })

  it('Escape закрывает меню', async () => {
    mountBar()
    await byText('File').trigger('click')
    document.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape'}))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('клик вне меню закрывает его', async () => {
    mountBar()
    await byText('File').trigger('click')
    document.body.dispatchEvent(new MouseEvent('mousedown', {bubbles: true}))
    await nextTick()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
  })

  it('верхний пункт без подменю запускается кликом', async () => {
    mountBar()
    await byText('About').trigger('click')
    expect(about).toHaveBeenCalledTimes(1)
    expect(byText('About').attributes('aria-haspopup')).toBeUndefined()
  })

  it('ArrowRight переходит между верхними пунктами, Enter запускает', async () => {
    mountBar()
    await byText('File').trigger('keydown', {key: 'ArrowRight'})
    expect(document.activeElement).toBe(byText('About').element)
    await byText('About').trigger('keydown', {key: 'Enter'})
    expect(about).toHaveBeenCalled()
  })

  it('ArrowRight на лист закрывает меню и не запускает пункт; Enter запускает', async () => {
    mountBar()
    await byText('File').trigger('click')
    await byText('File').trigger('keydown', {key: 'ArrowRight'})
    expect(document.activeElement).toBe(byText('About').element)
    expect(about).not.toHaveBeenCalled()
    expect(wrapper.find('[role="menu"]').exists()).toBe(false)
    await byText('About').trigger('keydown', {key: 'Enter'})
    expect(about).toHaveBeenCalledTimes(1)
  })

  it('ArrowDown на верхнем пункте открывает меню и фокусирует первый пункт', async () => {
    mountBar()
    await byText('File').trigger('keydown', {key: 'ArrowDown'})
    await nextTick()
    expect(document.activeElement).toBe(byText('Open').element)
  })

  it('ArrowLeft во вложенном подменю закрывает только его', async () => {
    mountBar()
    await byText('File').trigger('click')
    await byText('Settings').trigger('click')
    await byText('Deep').trigger('keydown', {key: 'ArrowLeft'})
    await nextTick()
    expect(wrapper.findAll('[role="menu"]')).toHaveLength(1)
    expect(document.activeElement).toBe(byText('Settings').element)
  })

  it('menu items show their icon; items without one keep an empty slot, menus without icons have no slot', async () => {
    mountBar([...items, {id: 'refs', label: 'Refs', children: [
      {id: 'cur', label: 'Currencies', icon: 'coins', run: action},
      {id: 'plain', label: 'Plain', run: action},
    ]}])
    await byText('Refs').trigger('click')
    expect(byText('Currencies').find('.icon-slot svg[aria-hidden="true"]').exists()).toBe(true)
    expect(byText('Currencies').text()).toBe('Currencies')
    expect(byText('Plain').find('.icon-slot').exists()).toBe(true)
    expect(byText('Plain').find('svg').exists()).toBe(false)
    await byText('File').trigger('click')
    expect(byText('Open').find('.icon-slot').exists()).toBe(false)
  })
})
