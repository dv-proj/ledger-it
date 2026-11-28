import type {InventJournal} from '@/api/gen/invent'
import {CORRECTION_OPERATION} from './inventForm'
import {useStockOutForm} from './writeoffForm'

// Форма журнала корректировки остатков: один склад, парные счета излишков (from_account_id) и недостач (to_account_id), знаковые количество и
// сумма строк; в общей форме парный счет недостач хранится как pairAccount. Остатки и автоподбор суммы недостачи - как у списания
export function useCorrectionForm(journal?: InventJournal) {
  const form = useStockOutForm(journal, CORRECTION_OPERATION)
  return {...form, deficitAccount: form.pairAccount, setDeficitAccount: form.setPairAccount}
}
