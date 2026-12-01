import {mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import {useEnums} from '@/enums/store'
import {setLanguage} from '@/i18n'
import GroupDetails from './GroupDetails.vue'
import {group} from './testData'

vi.mock('@/api/shell')

const acc = (id: string, fullCode: string, name: string) => ({id, full_code: fullCode, name})
const rowTexts = (w: ReturnType<typeof mount>) => w.findAll('.settings tbody tr').map((r) => r.findAll('td').map((c) => c.text()))

describe('GroupDetails', () => {
  beforeEach(() => {
    setLanguage('en_US')
    useEnums().costMethods.value = [{id: 'average', label: 'Average', sort_order: '100'}, {id: 'fifo', label: 'FIFO', sort_order: '200'}]
  })

  it('shows a hint when no group is selected', () => {
    const w = mount(GroupDetails, {props: {group: undefined}})
    expect(w.find('[data-test=details-empty]').text()).toBe('Select a group to see its settings.')
    expect(w.find('.settings').exists()).toBe(false)
  })

  it('shows only parameters with their effective values', () => {
    const g = group('2', '1', 1, {
      expense_on_purchase_effective: true,
      expense_account_effective: acc('11', '5~1', 'Costs'),
    })
    const w = mount(GroupDetails, {props: {group: g}})
    expect(w.findAll('.settings th').map((h) => h.text())).toEqual(['Setting', 'Effective'])
    expect(rowTexts(w)).toEqual([
      ['Expense on purchase', 'Yes'],
      ['Expense account', '5:1 Costs'],
      ['Income account', 'not set'],
      ['Cost of sales account', 'not set'],
      ['Cost method', 'Average'],
    ])
  })

  it('shows the effective costing method', () => {
    const w = mount(GroupDetails, {props: {group: group('2', '1', 1, {cost_method_effective_id: 'fifo'})}})
    expect(w.find('[data-test=details-cost-method]').findAll('td').map((c) => c.text())).toEqual(['Cost method', 'FIFO'])
  })

  it('follows the language', async () => {
    const w = mount(GroupDetails, {props: {group: group('2', '1', 1, {})}})
    setLanguage('ru_RU')
    await w.vm.$nextTick()
    expect(w.find('.title').text()).toBe('Настройки группы')
    expect(w.findAll('.settings th').map((h) => h.text())).toEqual(['Параметр', 'Действующее'])
  })
})
