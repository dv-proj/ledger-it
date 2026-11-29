import {ANALYTIC_SET_REVISIONS} from '@/analytics/setOptions'
import {contractSalaryAccountService} from '@/api/rpc'
import type {SalaryAccount} from '@/api/gen/contract_salary_account'
import {textMatches} from '@/catalog/filter'
import {useFlatCatalog} from '@/catalog/flatList'
import {t} from '@/i18n'

// Состояние окна справочника «Начисления и удержания по зарплате»: плоский список с сервера, выбор, удаление
// (удаление используемого вида отвергает backend: нарушение показывается сообщением)
export function useSalaryAccountList() {
  return useFlatCatalog<SalaryAccount>({
    idOf: (s) => s.id,
    load: async () => (await contractSalaryAccountService.listSalaryAccounts({})).salary_accounts,
    remove: async (id) => (await contractSalaryAccountService.deleteSalaryAccount({id})).violations,
    revision: 'salaryAccounts',
    dependsOn: ['accounts', ...ANALYTIC_SET_REVISIONS],
    deleteTitle: 'dialog.salary_account_delete.title',
    deleteErrorTitle: 'dialog.salary_account_delete.error_title',
    deleteText: (s) => t('dialog.salary_account_delete.text', {name: s.name}),
    matches: (s, text) => textMatches(text, s.name),
  })
}
