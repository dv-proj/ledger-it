import {nextTick, reactive} from 'vue'
import {describe, expect, it} from 'vitest'
import {useShell} from '@/shell/store'
import {reformatDateText, reformatFilterDatesOnFormatChange} from './filterDates'

describe('reformatDateText', () => {
  const iso = {date: 'YYYY-MM-DD', time: 'hh:mm:ss'}
  const ru = {date: 'DD.MM.YYYY', time: 'hh-mm-ss'}

  it('converts a date to the new format', () => {
    expect(reformatDateText('2025-11-27', iso, ru)).toBe('27.11.2025')
  })

  it('keeps the time only when it was entered', () => {
    expect(reformatDateText('2025-11-27 10:05:00', iso, ru)).toBe('27.11.2025 10-05-00')
  })

  it('leaves empty and unreadable text as is', () => {
    expect(reformatDateText('', iso, ru)).toBe('')
    expect(reformatDateText('abc', iso, ru)).toBe('abc')
  })
})

describe('reformatFilterDatesOnFormatChange', () => {
  it('rewrites filter dates when the database date format arrives', async () => {
    const shell = useShell()
    shell.dateFormat.value = 'YYYY-MM-DD'
    const filter = reactive({dateFrom: '2025-11-27', dateTo: '2027-11-27'})
    reformatFilterDatesOnFormatChange(filter)
    shell.dateFormat.value = 'DD.MM.YYYY'
    await nextTick()
    expect(filter).toEqual({dateFrom: '27.11.2025', dateTo: '27.11.2027'})
  })
})
