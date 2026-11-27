import {afterEach, describe, expect, it} from 'vitest'
import {firstFocusable, gridTarget, onGridKeydown, rowStartTarget, vGridNav} from './gridNav'
import {mount} from '@vue/test-utils'
import {defineComponent, h, withDirectives} from 'vue'

// Сетка: 3 строки по 3 ячейки; во второй строке среднее поле недоступно, в третьей - только для чтения
function makeTable(): HTMLTableElement {
  document.body.innerHTML = `
    <table id="grid"><tbody>
      <tr><td><input id="a0" value="x0"></td><td><button id="b0">b</button></td><td><input id="c0"></td></tr>
      <tr><td><input id="a1" value="x1"></td><td><input id="b1" disabled><input id="b1x" tabindex="-1"></td><td><input id="c1"></td></tr>
      <tr><td><input id="a2" value="x2"></td><td><input id="b2" readonly></td><td><table><tbody><tr><td><input id="n2"></td></tr></tbody></table></td></tr>
    </tbody></table>`
  return document.getElementById('grid') as HTMLTableElement
}
const byId = (id: string) => document.getElementById(id) as HTMLElement
const press = (el: Element, key: string, mods: Partial<KeyboardEventInit> = {ctrlKey: true}) => {
  const e = new KeyboardEvent('keydown', {key, bubbles: true, cancelable: true, ...mods})
  el.dispatchEvent(e)
  return e
}

afterEach(() => void (document.body.innerHTML = ''))

describe('gridTarget', () => {
  it('resolves the same column in the adjacent row', () => {
    const t = makeTable()
    expect(gridTarget(t, byId('a1'), -1)).toBe(byId('a0'))
    expect(gridTarget(t, byId('a1'), 1)).toBe(byId('a2'))
    expect(gridTarget(t, byId('c0'), 1)).toBe(byId('c1'))
  })

  it('returns null at the first and last row', () => {
    const t = makeTable()
    expect(gridTarget(t, byId('a0'), -1)).toBeNull()
    expect(gridTarget(t, byId('a2'), 1)).toBeNull()
  })

  it('skips disabled, readonly and tabindex=-1 controls', () => {
    const t = makeTable()
    expect(gridTarget(t, byId('b0'), 1)).toBeNull()
    expect(gridTarget(t, byId('b1'), 1)).toBeNull()
    expect(firstFocusable(byId('b0').parentElement!)).toBe(byId('b0'))
  })

  it('ignores cells of nested tables', () => {
    const t = makeTable()
    expect(gridTarget(t, byId('n2'), -1)).toBeNull()
  })
})

describe('onGridKeydown', () => {
  it('moves focus on Ctrl+Up/Down and selects the text', () => {
    const t = makeTable()
    t.addEventListener('keydown', (e) => onGridKeydown(t, e), true)
    byId('a0').focus()
    const e = press(byId('a0'), 'ArrowDown')
    expect(e.defaultPrevented).toBe(true)
    expect(document.activeElement).toBe(byId('a1'))
    const input = byId('a1') as HTMLInputElement
    expect([input.selectionStart, input.selectionEnd]).toEqual([0, 2])
    press(byId('a1'), 'ArrowUp')
    expect(document.activeElement).toBe(byId('a0'))
  })

  it('stays at the edge but still swallows the key', () => {
    const t = makeTable()
    t.addEventListener('keydown', (e) => onGridKeydown(t, e), true)
    let reached = false
    byId('a0').addEventListener('keydown', () => (reached = true))
    byId('a0').focus()
    const e = press(byId('a0'), 'ArrowUp')
    expect(e.defaultPrevented).toBe(true)
    expect(reached).toBe(false)
    expect(document.activeElement).toBe(byId('a0'))
  })

  it('ignores other keys and modifier combinations', () => {
    const t = makeTable()
    const handled = (key: string, mods: Partial<KeyboardEventInit>) => onGridKeydown(t, new KeyboardEvent('keydown', {key, ...mods}))
    expect(handled('ArrowDown', {})).toBe(false)
    expect(handled('ArrowLeft', {ctrlKey: true})).toBe(false)
    expect(handled('ArrowDown', {ctrlKey: true, altKey: true})).toBe(false)
    expect(handled('ArrowDown', {ctrlKey: true, metaKey: true})).toBe(false)
  })
})

describe('rowStartTarget', () => {
  it('resolves the first usable field of the adjacent row', () => {
    const t = makeTable()
    expect(rowStartTarget(t, byId('c1'), -1)).toBe(byId('a0'))
    expect(rowStartTarget(t, byId('c1'), 1)).toBe(byId('a2'))
    expect(rowStartTarget(t, byId('c0'), -1)).toBeNull()
  })

  it('moves focus to the first field of the next row on Ctrl+Shift+ArrowDown and selects its text', () => {
    const t = makeTable()
    byId('c0').focus()
    const e = press(byId('c0'), 'ArrowDown', {ctrlKey: true, shiftKey: true})
    expect(onGridKeydown(t, e)).toBe(true)
    expect(document.activeElement).toBe(byId('a1'))
    expect((byId('a1') as HTMLInputElement).selectionEnd).toBe(2)
  })
})

describe('vGridNav', () => {
  it('installs and removes the capture listener', async () => {
    const C = defineComponent({
      render: () => withDirectives(h('table', h('tbody', [0, 1].map((i) => h('tr', h('td', h('input', {id: `d${i}`})))))), [[vGridNav]]),
    })
    const w = mount(C, {attachTo: document.body})
    byId('d0').focus()
    press(byId('d0'), 'ArrowDown')
    expect(document.activeElement).toBe(byId('d1'))
    w.unmount()
  })
})
