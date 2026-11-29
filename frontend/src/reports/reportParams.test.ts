import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {reportParamsService} from '@/api/rpc'
import {createParamsSaver, dateCode, dateFromCode, idCode, idFromCode} from './reportParams'

vi.mock('@/api/rpc', () => ({reportParamsService: {getReportParams: vi.fn(), saveReportParams: vi.fn()}}))

describe('date codes', () => {
  it('stores dates as numbers and restores them in the database format', () => {
    expect(dateCode('', 'DD.MM.YYYY', 'hh:mm')).toBeNull()
    expect(dateCode('05.02.2026', 'DD.MM.YYYY', 'hh:mm')).toBe(20260205)
    expect(dateCode('05.02.2026 13:07', 'DD.MM.YYYY', 'hh:mm')).toBe(20260205130700)
    expect(dateCode('bad', 'DD.MM.YYYY', 'hh:mm')).toBeUndefined()
    expect(dateFromCode(20260205, 'YYYY-MM-DD', 'hh:mm')).toBe('2026-02-05')
    expect(dateFromCode(20260205130700, 'YYYY-MM-DD', 'hh:mm')).toBe('2026-02-05 13:07')
    expect(dateFromCode(null, 'YYYY-MM-DD', 'hh:mm')).toBe('')
    expect(dateFromCode(20260231, 'YYYY-MM-DD', 'hh:mm')).toBeUndefined()
    expect(dateFromCode('20260205', 'YYYY-MM-DD', 'hh:mm')).toBeUndefined()
  })

  it('stores ids as numbers', () => {
    expect(idCode('7')).toBe(7)
    expect(idCode('')).toBeNull()
    expect(idCode('0')).toBeNull()
    expect(idFromCode(7)).toBe('7')
    expect(idFromCode(null)).toBe('')
    expect(idFromCode('7')).toBeUndefined()
  })
})

describe('createParamsSaver', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.useFakeTimers()
    vi.mocked(reportParamsService.saveReportParams).mockResolvedValue({})
  })
  afterEach(() => vi.useRealTimers())

  it('debounces writes and skips unchanged sets', async () => {
    const saver = createParamsSaver('r', vi.fn(), 100)
    saver.remember({a: 1})
    saver.schedule({a: 1})
    await vi.advanceTimersByTimeAsync(100)
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
    saver.schedule({a: 2})
    saver.schedule({a: 3})
    await vi.advanceTimersByTimeAsync(100)
    expect(reportParamsService.saveReportParams).toHaveBeenCalledTimes(1)
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'r', params: {a: 3}})
  })

  it('flushes a pending write at once', async () => {
    const saver = createParamsSaver('r', vi.fn(), 100)
    saver.schedule({a: 1})
    saver.flush()
    expect(reportParamsService.saveReportParams).toHaveBeenCalledWith({report: 'r', params: {a: 1}})
    await vi.advanceTimersByTimeAsync(100)
    expect(reportParamsService.saveReportParams).toHaveBeenCalledTimes(1)
  })

  it('cancels a pending write', async () => {
    const saver = createParamsSaver('r', vi.fn(), 100)
    saver.schedule({a: 1})
    saver.reset()
    await vi.advanceTimersByTimeAsync(100)
    expect(reportParamsService.saveReportParams).not.toHaveBeenCalled()
  })
})
