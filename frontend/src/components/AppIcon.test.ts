import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
import {ICONS} from '@/icons/registry'
import {WINDOW_ICONS} from '@/icons/windows'
import AppIcon from './AppIcon.vue'

describe('AppIcon', () => {
  it('renders a decorative stroke svg from the registry', () => {
    const w = mount(AppIcon, {props: {name: 'coins'}})
    const svg = w.find('svg')
    expect(svg.exists()).toBe(true)
    expect(svg.attributes()).toMatchObject({'aria-hidden': 'true', viewBox: '0 0 24 24', width: '16', height: '16', stroke: 'currentColor', fill: 'none'})
    expect(w.findAll('path')).toHaveLength(ICONS.coins.length)
  })

  it('takes the size prop', () => {
    const svg = mount(AppIcon, {props: {name: 'tree', size: 20}}).find('svg')
    expect(svg.attributes('width')).toBe('20')
    expect(svg.attributes('height')).toBe('20')
  })

  it('renders nothing for an unknown name', () => {
    expect(mount(AppIcon, {props: {name: 'no-such-icon'}}).find('svg').exists()).toBe(false)
  })

  it('every window icon exists in the registry', () => {
    for (const name of Object.values(WINDOW_ICONS)) expect(ICONS[name], name).toBeDefined()
  })
})
