import {type Account, InheritedFlag} from '@/api/gen/account'

export const usd = {id: 'USD', symbol: '$', name: 'US Dollar', denom: 100}
export const uzs = {id: 'UZS', symbol: '', name: 'Som', denom: 1}

export const acc = (id: string, parent: string, level: number, over: Partial<Account> = {}): Account => ({
  id, level, has_children: false, parent_id: parent, code: id, name: `n${id}`, kind_id: '1', kind_name: 'Asset',
  currency: usd, balance: '0', total_balance: '0', missing_rates: [], has_operations: false, is_trading: false, is_virtual: false, full_code: id,
  default_analytic_set: undefined, default_analytic_set_effective: undefined,
  money_account: InheritedFlag.INHERITED_FLAG_UNSPECIFIED, money_account_effective: false, ...over,
})
