import {describe, expect, it} from 'vitest'
import {defaultParentId, kindRule, limitAccountCode, parentCandidates, subtreeIds} from './accountForm'
import {acc} from './testData'

// 1 -> (2 -> 3), 4
const tree = [
  acc('1', '0', 0, {has_children: true}),
  acc('2', '1', 1, {has_children: true}),
  acc('3', '2', 2),
  acc('4', '0', 0, {kind_id: 'income', kind_name: 'Revenue'}),
]

describe('parent candidates', () => {
  it('collects the subtree of an account', () => {
    expect([...subtreeIds(tree, '2')].sort()).toEqual(['2', '3'])
  })

  it('excludes the edited account and its descendants', () => {
    expect(parentCandidates(tree, '2').map((a) => a.id)).toEqual(['1', '4'])
    expect(parentCandidates(tree, '4').map((a) => a.id)).toEqual(['1', '2', '3'])
  })

  it('offers everything for a new account', () => {
    expect(parentCandidates(tree)).toHaveLength(4)
  })
})

describe('defaultParentId', () => {
  it('shares the parent of the selected account, top level without selection', () => {
    expect(defaultParentId(tree[2])).toBe('2')
    expect(defaultParentId(tree[0])).toBe('0')
    expect(defaultParentId(undefined)).toBe('0')
  })

})

describe('kinds', () => {
  it('a child takes the kind of its parent read-only, a top-level account chooses', () => {
    expect(kindRule(tree[3], 'assets')).toEqual({editable: false, kindId: 'income'})
    expect(kindRule(undefined, 'equity')).toEqual({editable: true, kindId: 'equity'})
  })
})

describe('limitAccountCode', () => {
  it('drops the segment separator', () => {
    expect(limitAccountCode('1~2')).toBe('12')
  })
})
