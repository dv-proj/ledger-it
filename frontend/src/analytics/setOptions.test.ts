import {describe, expect, it} from 'vitest'
import type {AnalyticSet, AnalyticValue} from '@/api/gen/analytic'
import {analyticSetChoices, analyticSetCode, analyticSetOptions, findAnalyticSet} from './setOptions'

const val = (id: string, analytic: string, fullCode: string, name: string): AnalyticValue => ({
  id, analytic_id: analytic, level: 0, has_children: false, parent_id: '0', code: id, full_code: fullCode, name,
})
// Элементы набора уже в порядке приоритета аналитик (как их отдает backend)
const sets: AnalyticSet[] = [
  {id: '7', signature: '1:10|2:20', items: [{analytic_id: '2', value: val('20', '2', 'PRJ~P', 'Project P')}, {analytic_id: '1', value: val('10', '1', 'DEP~A', 'Dept A')}]},
  {id: '8', signature: '1:11', items: [{analytic_id: '1', value: val('11', '1', 'B', 'Dept B')}]},
]

describe('analytic set options', () => {
  it('joins full codes and names of the values in item order with "; "', () => {
    expect(analyticSetOptions(sets, ':')).toEqual([
      {id: '7', code: 'PRJ:P; DEP:A', name: 'Project P; Dept A'},
      {id: '8', code: 'B', name: 'Dept B'},
    ])
  })

  it('finds a set by its code ignoring case and spaces; empty text finds nothing', () => {
    const options = analyticSetOptions(sets, ':')
    expect(findAnalyticSet(options, ' prj:p; dep:a ')?.id).toBe('7')
    expect(findAnalyticSet(options, 'PRJ:P')).toBeUndefined()
    expect(findAnalyticSet(options, '')).toBeUndefined()
  })

  it('makes picker choices: value and label are the code, detail is the name', () => {
    expect(analyticSetChoices(analyticSetOptions(sets, ':'))).toEqual([
      {value: 'PRJ:P; DEP:A', label: 'PRJ:P; DEP:A', detail: 'Project P; Dept A'},
      {value: 'B', label: 'B', detail: 'Dept B'},
    ])
  })

  it('shows the reference code with the database separator', () => {
    expect(analyticSetCode('PRJ~P; DEP~A', '/')).toBe('PRJ/P; DEP/A')
  })
})
