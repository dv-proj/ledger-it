import {computed, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractLoanPaymentInput} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {formatMoney, parseScaled} from '@/format/scaled'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {contractMoney, type OperationCopy, useOperationCore} from './operationForm'

export type LoanPaymentField = 'body' | 'interest' | 'account_id'
// Соответствие поля нарушения (backend) полю формы; остальные (id, amount) - общие сообщения
const FIELD_MAP: Record<string, LoanPaymentField | 'date_time'> = {date_time: 'date_time', body: 'body', interest: 'interest', account_id: 'account_id'}

/**
 * Форма «Платежа» по кредиту: дата-время, гашение тела, проценты (итог показывается), счет оплаты (пусто - по реквизитам кредита), примечание.
 * Правила проверки живут на backend.
 */
export function useLoanPaymentForm(contract: Contract, batch?: ContractBatch, copy?: OperationCopy) {
  const shell = useShell()
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)

  const body = ref('')
  const interest = ref('')
  // Счет оплаты; '' - счет оплаты из реквизитов кредита
  const account = ref('')

  const accounts = useContractAccounts()
  const defaultRef = contract.loan?.payment_account
  accounts.seed(defaultRef)

  const core = useOperationCore<LoanPaymentField>({
    batch,
    fieldMap: FIELD_MAP,
    fill: (b) => {
      body.value = minorText(b.body, denom, separator())
      interest.value = minorText(b.interest, denom, separator())
      accounts.seed(b.account)
      account.value = refId(b.account)
    },
    save: (current, date_time): Promise<ContractBatchResult> => {
      const input: ContractLoanPaymentInput = {
        date_time, note: core.note.value, account_id: account.value || '0', body: parseScaled(body.value, denom, separator()), interest: parseScaled(interest.value, denom, separator()),
      }
      return current
        ? contractService.updateLoanPayment({id: current.id, payment: input})
        : contractService.createLoanPayment({contract_id: contract.id, payment: input})
    },
  })
  const {tr, clear} = core

  // Итог платежа: тело + проценты (минимальные единицы, BigInt)
  const total = computed(() => {
    const sum = BigInt(parseScaled(body.value, denom, separator())) + BigInt(parseScaled(interest.value, denom, separator()))
    return formatMoney(sum.toString(), contract.currency, separator())
  })
  const defaultAccount = computed(() => {
    const id = refId(defaultRef)
    return id ? accounts.text(id) : ''
  })
  const emptyLabel = computed(() => (defaultAccount.value ? tr('contract.loan_op.account_default', {account: defaultAccount.value}) : tr('picker.not_set')))
  const accountText = computed(() => (account.value ? accounts.text(account.value) : emptyLabel.value))

  if (batch) core.load(batch)
  else if (copy) core.copy(copy)
  void accounts.load()

  const setBody = (value: string): void => {
    body.value = value
    clear('body')
  }
  const setInterest = (value: string): void => {
    interest.value = value
    clear('interest')
  }
  const setAccount = (id: string): void => {
    account.value = id
    clear('account_id')
  }

  return {...core, body, interest, total, account, digits, currencyMark, accounts, emptyLabel, accountText, setBody, setInterest, setAccount}
}
