import {mount} from '@vue/test-utils'
import {afterEach, describe, expect, it} from 'vitest'
import {nextTick} from 'vue'
import DropdownPanel from './DropdownPanel.vue'

const make = () =>
  mount(DropdownPanel, {
    props: {label: 'Menu'},
    attrs: {'data-test': 'trigger'},
    slots: {default: `<template #default="{close}"><button type="button" data-test="a" @click="close()">A</button><button type="button" data-test="b">B</button></template>`},
    attachTo: document.body,
  })
const key = async (w: ReturnType<typeof make>, k: string) => {
  await w.find('.dropdown').trigger('keydown', {key: k})
  await nextTick()
}

describe('DropdownPanel', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it('opens by the button, passes attributes to the button and focuses the first item', async () => {
    const w = make()
    expect(w.find('[role=menu]').exists()).toBe(false)
    await w.find('[data-test=trigger]').trigger('click')
    expect(w.find('[role=menu]').exists()).toBe(true)
    expect(w.find('[data-test=trigger]').attributes('aria-expanded')).toBe('true')
    expect(document.activeElement).toBe(w.find('[data-test=a]').element)
    await w.find('[data-test=trigger]').trigger('click')
    expect(w.find('[role=menu]').exists()).toBe(false)
    w.unmount()
  })

  it('moves focus with the arrow keys cyclically and closes with Escape, returning focus to the button', async () => {
    const w = make()
    await w.find('[data-test=trigger]').trigger('click')
    await key(w, 'ArrowDown')
    expect(document.activeElement).toBe(w.find('[data-test=b]').element)
    await key(w, 'ArrowDown')
    expect(document.activeElement).toBe(w.find('[data-test=a]').element)
    await key(w, 'ArrowUp')
    expect(document.activeElement).toBe(w.find('[data-test=b]').element)
    await key(w, 'Escape')
    expect(w.find('[role=menu]').exists()).toBe(false)
    expect(document.activeElement).toBe(w.find('[data-test=trigger]').element)
    w.unmount()
  })

  it('closes from the slot and when the focus leaves the component', async () => {
    const w = make()
    await w.find('[data-test=trigger]').trigger('click')
    await w.find('[data-test=a]').trigger('click')
    expect(w.find('[role=menu]').exists()).toBe(false)
    await w.find('[data-test=trigger]').trigger('click')
    await w.find('.dropdown').trigger('focusout', {relatedTarget: document.body})
    expect(w.find('[role=menu]').exists()).toBe(false)
    w.unmount()
  })

  it('handles arrows pressed outside the panel while it is open (focus stayed elsewhere)', async () => {
    const outside = document.createElement('button')
    document.body.appendChild(outside)
    const w = make()
    await w.find('[data-test=trigger]').trigger('click')
    await nextTick()
    // событие приходит от элемента вне панели (фокус по какой-то причине остался там)
    outside.dispatchEvent(new KeyboardEvent('keydown', {key: 'ArrowUp', bubbles: true, cancelable: true}))
    expect((document.activeElement as HTMLElement).dataset.test).toBe('b')
    outside.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true, cancelable: true}))
    await nextTick()
    expect(w.find('.dropdown-panel').exists()).toBe(false)
    w.unmount()
  })
})
