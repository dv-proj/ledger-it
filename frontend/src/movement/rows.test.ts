import {describe, expect, it} from 'vitest'
import {movementRows} from './rows'
import {movement} from './testData'

const fmt = {decimalSeparator: ',', codeSeparator: ':', dateTime: (s: string) => `dt${s}`}

describe('movementRows', () => {
  it('formats the account, currency and the grouped totals', () => {
    const [row] = movementRows([movement('1', {income_sum: '123456789', expense_sum: '0', saldo: '-100000'})], fmt)
    expect(row).toEqual({
      id: '1', dateTime: 'dt20261105103000', account: '20 Bank', currency: 'USD', income: '1\u00A0234\u00A0567,89 $', expense: '', saldo: '-1\u00A0000,00 $', posted: false, note: 'note1',
    })
  })
})
