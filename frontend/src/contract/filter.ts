import type {ListContractsRequest} from '@/api/gen/contract'

// Поля фильтра списка договоров в том виде, как их вводит пользователь
export interface ContractFilter {
  // номер договора (подстрока id); пусто - любой
  number: string
  // id вида; '' - любой
  kind: string
  // id состояния; '' - любое
  state: string
  // id набора аналитик; '' - любой
  analyticSet: string
}

export const EMPTY_CONTRACT_FILTER: ContractFilter = {number: '', kind: '', state: '', analyticSet: ''}

/** Ввод фильтра -> запрос списка; пустой выбор - без ограничения ('' у вида и состояния, "0" у набора аналитик). */
export const toContractRequest = (filter: ContractFilter): ListContractsRequest => ({
  number: filter.number, kind_id: filter.kind, state_id: filter.state, analytic_set_id: filter.analyticSet || '0',
})
