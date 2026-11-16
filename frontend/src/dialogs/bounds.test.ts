import {describe, expect, it} from 'vitest'
import {clampRect, isValidRect, MIN_SIZE, moveRect, resizeRect, restoreRect} from './bounds'

const viewport = {width: 1000, height: 700}

describe('isValidRect', () => {
  it('accepts positive sizes only', () => {
    expect(isValidRect({x: 0, y: 0, width: 10, height: 10})).toBe(true)
    expect(isValidRect({x: -5, y: 3, width: 10, height: 10})).toBe(true)
    expect(isValidRect({x: 0, y: 0, width: 0, height: 10})).toBe(false)
    expect(isValidRect({x: 0, y: 0, width: 10, height: -1})).toBe(false)
    expect(isValidRect({x: NaN, y: 0, width: 10, height: 10})).toBe(false)
  })
})

describe('clampRect', () => {
  it('keeps a rectangle that already fits', () => {
    const r = {x: 100, y: 50, width: 400, height: 300}
    expect(clampRect(r, viewport)).toEqual(r)
  })

  it('moves a rectangle back inside the viewport', () => {
    expect(clampRect({x: -40, y: 900, width: 400, height: 300}, viewport)).toEqual({x: 0, y: 400, width: 400, height: 300})
    expect(clampRect({x: 900, y: 0, width: 400, height: 300}, viewport)).toEqual({x: 600, y: 0, width: 400, height: 300})
  })

  it('shrinks an oversized rectangle to the viewport and raises a tiny one to the minimum', () => {
    expect(clampRect({x: 10, y: 10, width: 3000, height: 2000}, viewport)).toEqual({x: 0, y: 0, width: 1000, height: 700})
    expect(clampRect({x: 10, y: 10, width: 50, height: 20}, viewport)).toEqual({x: 10, y: 10, ...MIN_SIZE})
  })

  it('never exceeds a viewport smaller than the minimum size', () => {
    expect(clampRect({x: 5, y: 5, width: 500, height: 500}, {width: 200, height: 100})).toEqual({x: 0, y: 0, width: 200, height: 100})
  })
})

describe('moveRect', () => {
  const start = {x: 100, y: 100, width: 400, height: 300}

  it('shifts by the delta', () => {
    expect(moveRect(start, 30, -20, viewport)).toEqual({x: 130, y: 80, width: 400, height: 300})
  })

  it('does not leave the viewport', () => {
    expect(moveRect(start, -500, -500, viewport)).toEqual({x: 0, y: 0, width: 400, height: 300})
    expect(moveRect(start, 5000, 5000, viewport)).toEqual({x: 600, y: 400, width: 400, height: 300})
  })
})

describe('resizeRect', () => {
  const start = {x: 100, y: 100, width: 400, height: 300}

  it('resizes by the bottom-right corner keeping the top-left fixed', () => {
    expect(resizeRect(start, 'se', 50, 40, viewport)).toEqual({x: 100, y: 100, width: 450, height: 340})
  })

  it('resizes by the left and top edges keeping the opposite edges fixed', () => {
    expect(resizeRect(start, 'w', -60, 99, viewport)).toEqual({x: 40, y: 100, width: 460, height: 300})
    expect(resizeRect(start, 'n', 99, 30, viewport)).toEqual({x: 100, y: 130, width: 400, height: 270})
  })

  it('stops at the minimum size', () => {
    expect(resizeRect(start, 'se', -1000, -1000, viewport)).toEqual({x: 100, y: 100, ...MIN_SIZE})
    expect(resizeRect(start, 'nw', 1000, 1000, viewport)).toEqual({x: 180, y: 240, ...MIN_SIZE})
  })

  it('stops at the viewport edges', () => {
    expect(resizeRect(start, 'se', 5000, 5000, viewport)).toEqual({x: 100, y: 100, width: 900, height: 600})
    expect(resizeRect(start, 'nw', -5000, -5000, viewport)).toEqual({x: 0, y: 0, width: 500, height: 400})
  })
})

describe('restoreRect', () => {
  it('returns undefined for missing or invalid bounds', () => {
    expect(restoreRect(undefined, viewport)).toBeUndefined()
    expect(restoreRect({x: 0, y: 0, width: 0, height: 0}, viewport)).toBeUndefined()
  })

  it('fits the saved bounds into a smaller viewport', () => {
    expect(restoreRect({x: 800, y: 500, width: 600, height: 400}, {width: 700, height: 500}))
      .toEqual({x: 100, y: 100, width: 600, height: 400})
  })
})
