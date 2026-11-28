import {describe, expect, it} from 'vitest'
import type {Violation} from '@/api/gen/common'
import {violationText} from './violationText'

const ctx = {language: 'en_US', decimalSeparator: ',', denomOf: (id: string) => ({USD: 100, UZS: 1})[id], dateTime: (s: string) => `at ${s}`}
const v = (key: string, params: Record<string, string>): Violation => ({field: 'lines', key, params, message: 'fallback'})

describe('violationText', () => {
  it('formats the unbalanced difference and falls back to the backend message', () => {
    expect(violationText(v('error.batch_unbalanced', {currency_id: 'USD', sum: '-150', denom: '100'}), ctx)).toContain('difference -1,50')
    expect(violationText(v('error.unknown_key', {}), ctx)).toBe('fallback')
  })

  it('formats the currency list of the max-currencies violation', () => {
    expect(violationText(v('error.batch_max_currencies', {currencies: 'EUR,USD,UZS'}), ctx)).toContain('at most two currencies')
  })
  it.each([
    ['error.line_item_unknown', {id: '9'}, 'Unknown item: 9.', 'Неизвестная номенклатура: 9.'],
    ['error.line_location_unknown', {id: '4'}, 'Unknown location: 4.', 'Неизвестное место хранения: 4.'],
    ['error.line_stock_incomplete', {}, 'Choose both an item and a location: stock is tracked per location.', 'Укажите и номенклатуру, и место хранения: остатки ведутся по местам хранения.'],
    ['error.line_qty_without_item', {}, 'The quantity needs an item: choose an item or clear the quantity.', 'Количество требует номенклатуры: выберите номенклатуру или очистите количество.'],
    ['error.line_qty_sign', {}, 'The quantity and the amount must have the same sign.', 'Знак количества должен совпадать со знаком суммы.'],
    ['error.stock_insufficient', {item: 'Milk', location: 'W1', account: '10', currency: 'USD'}, 'Not enough stock of Milk in W1: the balance cannot become negative.',
      'Недостаточно остатка Milk на складе W1: остаток не может стать отрицательным.'],
    ['error.stock_unpost_insufficient', {item: 'Milk', location: 'W1', account: '10', currency: 'USD'}, 'Cannot unpost: the stock of Milk in W1 from this batch has already been used.',
      'Нельзя снять проведение: остаток Milk на складе W1 из этой операции уже израсходован.'],
  ])('translates the stock violation %s in both languages', (key, params, en, ru) => {
    expect(violationText(v(key, params), ctx)).toBe(en)
    expect(violationText(v(key, params), {...ctx, language: 'ru_RU'})).toBe(ru)
  })

  it('shows account codes in the params with the DB code separator and lists currencies', () => {
    const text = violationText(v('error.account_currency_subaccount_missing', {account: 'EXPENSES~GOODS', currencies: 'EUR,USD'}), {...ctx, codeSeparator: ':'})
    expect(text).toBe('Account EXPENSES:GOODS has no subaccount in EUR, USD. Create a subaccount in one of these currencies.')
  })
})
