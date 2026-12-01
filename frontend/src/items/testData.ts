import type {Item} from '@/api/gen/item'
import {ExpenseOnPurchase, type ItemGroup} from '@/api/gen/itemgroup'

export const group = (id: string, parent: string, level: number, over: Partial<ItemGroup> = {}): ItemGroup => ({
  id, level, has_children: false, parent_id: parent, code: id, full_code: id, name: `Group ${id}`, has_items: false,
  expense_on_purchase: ExpenseOnPurchase.EXPENSE_ON_PURCHASE_UNSPECIFIED, expense_on_purchase_effective: false, expense_account: undefined, expense_account_effective: undefined, income_account: undefined, income_account_effective: undefined, cost_account: undefined, cost_account_effective: undefined, cost_method_id: '', cost_method_effective_id: 'average', ...over,
})

// 1 -> (2, 3), 4
export const groupTree = [
  group('1', '0', 0, {has_children: true}),
  group('2', '1', 1, {full_code: '1~2'}),
  group('3', '1', 1, {full_code: '1~3'}),
  group('4', '0', 0),
]

export const item = (id: string, over: Partial<Item> = {}): Item => ({
  id, sku: `SKU${id}`, name: `Item ${id}`,
  group: {id: '2', full_code: '1~2', name: 'Group 2'},
  type: {id: 'item', label: 'item'},
  unit: {id: '1', code: 'pcs', name: 'Pieces', denom: 1},
  has_stocks: false,
  has_operations: false,
  cost_method_effective_id: 'average',
  ...over,
})

export const itemTypes = [{id: 'item', label: 'item'}, {id: 'service', label: 'service'}]
export const unitList = [
  {id: '1', code: 'pcs', name: 'Pieces', denom: 1, used: true},
  {id: '2', code: 'kg', name: 'Kilograms', denom: 1000, used: false},
]
