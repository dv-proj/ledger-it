import {describe, expect, it} from 'vitest'
import type {Analytic, AnalyticSet, AnalyticValue} from '@/api/gen/analytic'
import {analyticChoices, buildConditions, byPriority, setCell, valueChoices, valueLabel, valuesByAnalytic} from './options'

const an = (id: string, sort: string, code = `A${id}`): Analytic => ({id, code, name: `Name ${id}`, sort_order: sort, check_hierarchy: false})
const val = (id: string, analytic: string, level = 0, fullCode = `F${id}`): AnalyticValue => ({
  id, analytic_id: analytic, level, has_children: false, parent_id: '0', code: id, full_code: fullCode, name: `V${id}`,
})

describe('analytic options', () => {
  it('orders analytics by sort order, then id', () => {
    expect(byPriority([an('3', '2'), an('1', '10'), an('2', '2')]).map((a) => a.id)).toEqual(['2', '3', '1'])
  })

  it('builds conditions in priority order and skips empty values', () => {
    const analytics = [an('1', '3'), an('2', '1'), an('3', '2')]
    expect(buildConditions(analytics, {'1': '10', '2': '20', '3': ''})).toEqual([
      {analytic_id: '2', value_id: '20'},
      {analytic_id: '1', value_id: '10'},
    ])
    expect(buildConditions(analytics, {'1': '0'})).toEqual([])
    expect(buildConditions(analytics, {})).toEqual([])
  })

  it('shows a set cell as the full code with the DB separator and name, empty when the analytic is absent', () => {
    const set: AnalyticSet = {id: '7', signature: '1:10', items: [{analytic_id: '1', value: val('10', '1', 0, 'CF~IN')}]}
    expect(setCell(set, '1', '.')).toBe('CF.IN V10')
    expect(setCell(set, '2', '.')).toBe('')
  })

  it('makes picker choices with ids as values and keeps the server order', () => {
    expect(analyticChoices([an('2', '1', 'DEP')])).toEqual([{value: '2', label: 'DEP', detail: 'Name 2'}])
    expect(valueChoices([val('5', '1', 1, 'A~B')], '/')).toEqual([{value: '5', label: 'A/B', detail: 'V5', level: 1}])
    expect(valueLabel({full_code: 'X~Y', name: ''}, ':')).toBe('X:Y')
  })

  it('groups values by analytic', () => {
    const g = valuesByAnalytic([val('1', '1'), val('2', '2'), val('3', '1')])
    expect(g.get('1')!.map((v) => v.id)).toEqual(['1', '3'])
    expect(g.get('2')!.map((v) => v.id)).toEqual(['2'])
  })
})
