import {mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {ExpenseOnPurchase} from '@/api/gen/itemgroup'
import {setLanguage} from '@/i18n'
import GroupDetails from './GroupDetails.vue'
import {group, groupTree} from './testData'

vi.mock('@/api/shell')

const acc = (id: string, fullCode: string, name: string) => ({id, full_code: fullCode, name})
const rowTexts = (w: ReturnType<typeof mount>) => w.findAll('.settings tbody tr').map((r) => r.findAll('td').map((c) => c.text()))

describe('GroupDetails', () => {
  beforeEach(() => setLanguage('en_US'))

  it('shows a hint when no group is selected', () => {
    const w = mount(GroupDetails, {props: {group: undefined, groups: groupTree}})
    expect(w.find('[data-test=details-empty]').text()).toBe('Select a group to see its settings.')
    expect(w.find('.settings').exists()).toBe(false)
  })

  it('shows own and effective values; a value without its own account is marked inherited', () => {
    const g = group('2', '1', 1, {
      full_code: '1~2', name: 'Goods', has_items: true,
      default_account: acc('10', '41', 'Stock'), default_account_effective: acc('10', '41', 'Stock'),
      expense_on_purchase: ExpenseOnPurchase.EXPENSE_ON_PURCHASE_NO, expense_on_purchase_effective: false,
      expense_account_effective: acc('11', '5~1', 'Costs'),
      income_account: acc('12', '4~1', 'Sales'), income_account_effective: acc('12', '4~1', 'Sales'),
    })
    const w = mount(GroupDetails, {props: {group: g, groups: groupTree}})
    expect(w.find('[data-test=details-full-code]').text()).toBe('1:2')
    expect(w.find('[data-test=details-name]').text()).toBe('Goods')
    expect(w.find('[data-test=details-parent]').text()).toBe('1 Group 1')
    expect(w.find('[data-test=details-has-items]').text()).toBe('yes')
    expect(w.findAll('.settings th').map((h) => h.text())).toEqual(['Setting', 'Own', 'Effective'])
    expect(rowTexts(w)).toEqual([
      ['Default stock account', '41 Stock', '41 Stock'],
      ['Expense on purchase', 'No', 'No'],
      ['Expense account', 'not set', '5:1 Costs (inherited)'],
      ['Income account', '4:1 Sales', '4:1 Sales'],
      ['Cost of sales account', 'not set', 'not set'],
    ])
  })

  it('marks an inherited expense flag and shows its effective value', () => {
    const g = group('4', '0', 0, {expense_on_purchase_effective: true, cost_account_effective: acc('13', '5~2', 'COGS')})
    const w = mount(GroupDetails, {props: {group: g, groups: groupTree}})
    expect(w.find('[data-test=details-parent]').text()).toBe('— top level —')
    expect(w.find('[data-test=details-has-items]').text()).toBe('no')
    const rows = Object.fromEntries(w.findAll('.settings tbody tr').map((r) => [r.attributes('data-test'), r.findAll('td').map((c) => c.text())]))
    expect(rows['details-expense-on-purchase']).toEqual(['Expense on purchase', 'Inherit', 'Yes (inherited)'])
    expect(rows['details-cost-account']).toEqual(['Cost of sales account', 'not set', '5:2 COGS (inherited)'])
  })

  it('follows the selected group and the language', async () => {
    const w = mount(GroupDetails, {props: {group: group('2', '1', 1, {name: 'A'}), groups: groupTree}})
    expect(w.find('[data-test=details-name]').text()).toBe('A')
    await w.setProps({group: group('3', '1', 1, {name: 'B'})})
    expect(w.find('[data-test=details-name]').text()).toBe('B')
    setLanguage('ru_RU')
    await w.vm.$nextTick()
    expect(w.find('.title').text()).toBe('Настройки группы')
    expect(w.findAll('.settings th').map((h) => h.text())).toEqual(['Параметр', 'Собственное', 'Действующее'])
  })
})
