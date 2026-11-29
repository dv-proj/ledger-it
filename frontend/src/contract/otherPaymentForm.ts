import {computed, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractOtherPaymentInput} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {parseScaled} from '@/format/scaled'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {contractMoney, type OperationCopy, useOperationCore} from './operationForm'

export type OtherPaymentField = 'amount' | 'expense_account_id' | 'account_id'
// Соответствие поля нарушения (backend) полю формы; остальные (id) - общие сообщения
const FIELD_MAP: Record<string, OtherPaymentField | 'date_time'> = {date_time: 'date_time', amount: 'amount', expense_account_id: 'expense_account_id', account_id: 'account_id'}

/**
 * Форма «Прочего платежа» по вкладу, кредиту или договору с поставщиком (пени, штрафы, комиссии и т. п.): дата-время, сумма, счет расхода
 * (обязателен; у договора с поставщиком по умолчанию - счет издержек договора), счет оплаты (пусто - по реквизитам договора: счет зачисления
 * вклада или счет оплаты кредита), примечание. Правила проверки живут на backend.
 */
export function useOtherPaymentForm(contract: Contract, batch?: ContractBatch, copy?: OperationCopy) {
  const shell = useShell()
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)

  const amount = ref('')
  const expenseAccount = ref('')
  // Счет оплаты; '' - счет по умолчанию из реквизитов договора
  const account = ref('')

  const accounts = useContractAccounts()
  // Счет оплаты по умолчанию: у вклада - счет зачисления, у кредита - счет оплаты
  const defaultRef = contract.loan?.payment_account ?? contract.deposit?.payout_account
  accounts.seed(defaultRef)

  const core = useOperationCore<OtherPaymentField>({
    batch,
    fieldMap: FIELD_MAP,
    fill: (b) => {
      amount.value = minorText(b.amount, denom, separator())
      accounts.seed(b.expense_account)
      accounts.seed(b.account)
      expenseAccount.value = refId(b.expense_account)
      account.value = refId(b.account)
    },
    save: (current, date_time): Promise<ContractBatchResult> => {
      const input: ContractOtherPaymentInput = {
        date_time, note: core.note.value, expense_account_id: expenseAccount.value || '0', account_id: account.value || '0', amount: parseScaled(amount.value, denom, separator()),
      }
      return current
        ? contractService.updateOtherPayment({id: current.id, other_payment: input})
        : contractService.createOtherPayment({contract_id: contract.id, other_payment: input})
    },
  })
  const {tr, clear} = core

  const defaultAccount = computed(() => {
    const id = refId(defaultRef)
    return id ? accounts.text(id) : ''
  })
  const emptyLabel = computed(() => (defaultAccount.value ? tr('contract.other_payment.account_default', {account: defaultAccount.value}) : tr('picker.not_set')))
  const accountText = (id: string, empty: string): string => (id ? accounts.text(id) : empty)

  // Счет оплаты по умолчанию есть в реквизитах договора (у договора с поставщиком его нет)
  const hasDefaultAccount = !!refId(defaultRef)

  if (batch) core.load(batch)
  else if (copy) core.copy(copy)
  else if (refId(contract.vendor?.expense_account)) {
    accounts.seed(contract.vendor?.expense_account)
    expenseAccount.value = refId(contract.vendor?.expense_account)
  }
  void accounts.load()

  const setAmount = (value: string): void => {
    amount.value = value
    clear('amount')
  }
  const setExpenseAccount = (id: string): void => {
    expenseAccount.value = id
    clear('expense_account_id')
  }
  const setAccount = (id: string): void => {
    account.value = id
    clear('account_id')
  }

  return {...core, amount, expenseAccount, account, digits, currencyMark, accounts, emptyLabel, hasDefaultAccount, accountText, setAmount, setExpenseAccount, setAccount}
}
