import type {InventJournal} from '@/api/gen/invent'
import {CORRECTION_OPERATION} from './inventForm'
import {useStockOutForm} from './writeoffForm'

// Форма журнала корректировки остатков: один склад, парные счета излишков (from_account_id) и недостач (to_account_id), счет остатка и знаковые
// количество и сумма - у каждой строки. В общей форме парный счет излишков хранится как stockAccount, парный счет недостач - как pairAccount;
// здесь они получают свои имена. Остатки и автоподбор суммы недостачи - как у списания
export function useCorrectionForm(journal?: InventJournal) {
  const form = useStockOutForm(journal, CORRECTION_OPERATION)
  return {
    ...form,
    surplusAccount: form.stockAccount, deficitAccount: form.pairAccount,
    setSurplusAccount: form.setStockAccount, setDeficitAccount: form.setPairAccount,
  }
}
