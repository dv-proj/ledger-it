import {describe, expect, it} from 'vitest'
import {applyWidths, clampWidth, defaultWidths, resizedWidth, toSaveWidths, totalWidth} from './columnWidths'
import type {ColumnDef} from './columnWidths'

const cols: ColumnDef[] = [
  {key: 'a', defaultWidth: 100, minWidth: 40},
  {key: 'b', minWidth: 50},
]

describe('columnWidths', () => {
  it('clamps to the minimum and rounds', () => {
    expect(clampWidth(10, 40)).toBe(40)
    expect(clampWidth(100.6, 40)).toBe(101)
    expect(clampWidth(NaN, 40)).toBe(40)
  })

  it('builds default widths with a fallback', () => {
    expect(defaultWidths(cols)).toEqual({a: 100, b: 120})
  })

  it('applies saved widths, ignoring unknown keys and invalid values', () => {
    expect(applyWidths(cols, {a: 200, b: -5, zzz: 300})).toEqual({a: 200, b: 120})
    expect(applyWidths(cols, {a: 10})).toEqual({a: 40, b: 120})
    expect(applyWidths(cols, null)).toEqual({a: 100, b: 120})
  })

  it('computes the resized width with clamping', () => {
    expect(resizedWidth(100, 30, 40)).toBe(130)
    expect(resizedWidth(100, -200, 40)).toBe(40)
  })

  it('keeps only positive integers for saving', () => {
    expect(toSaveWidths({a: 10, b: 0, c: -1, d: 1.5, '': 5})).toEqual({a: 10})
  })

  it('sums widths', () => {
    expect(totalWidth(cols, {a: 10, b: 20})).toBe(30)
  })
})
