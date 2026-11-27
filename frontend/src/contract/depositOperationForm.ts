import {computed, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {minorText, refId} from '@/docform/fields'
import {parseScaled} from '@/format/scaled'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {enumLabel} from './labels'
import {contractMoney, type OperationCopy, useOperationCore} from './operationForm'
import {type AmountOperationId, DRAWDOWN_OPERATION} from './operationRows'

export type DepositOperationField = 'amount' | 'account_id'
// Соответствие поля нарушения (backend) полю формы; остальные нарушения (id, operation_id) - общие сообщения
const FIELD_MAP: Record<string, DepositOperationField | 'date_time'> = {date_time: 'date_time', amount: 'amount', account_id: 'account_id'}

/**
 * Состояние и отправка формы операции «сумма + счет»: операции вклада (пополнение, частичное снятие, начисление процентов) и получение кредита.
 * Создание, если batch не задана, иначе изменение непроведенной операции; проведенная - только просмотр. Правила проверки живут на backend.
 */
export function useDepositOperationForm(contract: Contract, operationId: AmountOperationId, batch?: ContractBatch, copy?: OperationCopy) {
  const shell = useShell()
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)
  const isDrawdown = operationId === DRAWDOWN_OPERATION

  const amount = ref('')
  // Счет-корреспондент; '' - счет по умолчанию из условий договора (у пополнения его нет)
  const account = ref('')

  const accounts = useContractAccounts()
  const dep = contract.deposit
  accounts.seed(dep?.interest_account)
  accounts.seed(dep?.payout_account)
  accounts.seed(contract.loan?.payment_account)

  const core = useOperationCore<DepositOperationField>({
    batch,
    fieldMap: FIELD_MAP,
    fill: (b) => {
      amount.value = minorText(b.amount, denom, separator())
      accounts.seed(b.account)
      account.value = refId(b.account)
    },
    save: (current, date_time): Promise<ContractBatchResult> => {
      const input = {date_time, note: core.note.value, account_id: account.value || '0', amount: parseScaled(amount.value, denom, separator())}
      if (isDrawdown) {
        return current
          ? contractService.updateLoanDrawdown({id: current.id, drawdown: input})
          : contractService.createLoanDrawdown({contract_id: contract.id, drawdown: input})
      }
      return current
        ? contractService.updateDepositOperation({id: current.id, deposit_operation: input})
        : contractService.createDepositOperation({contract_id: contract.id, operation_id: operationId, deposit_operation: input})
    },
  })
  const {tr, clear} = core

  const operationLabel = computed(() => enumLabel('contract_operation', batch?.operation ?? {id: operationId, label: operationId}))
  // Подпись поля счета: у пополнения - счет списания, у снятия и получения кредита - счет зачисления, у процентов - счет дохода
  const accountLabel = computed(() => tr(`contract.deposit_op.field.account_${operationId}`))
  // Счет по умолчанию (пустое поле): у снятия - счет зачисления, у процентов - счет дохода по условиям вклада; у получения кредита - счет оплаты; у пополнения нет
  const defaultAccount = computed(() => {
    const r = operationId === 'withdraw' ? dep?.payout_account : operationId === 'interest' ? dep?.interest_account : isDrawdown ? contract.loan?.payment_account : undefined
    const id = refId(r)
    return id ? accounts.text(id) : ''
  })
  const emptyLabel = computed(() => (defaultAccount.value
    ? tr(isDrawdown ? 'contract.loan_op.account_default' : 'contract.deposit_op.account_default', {account: defaultAccount.value})
    : tr('picker.not_set')))

  if (batch) core.load(batch)
  else if (copy) core.copy(copy)
  void accounts.load()

  const setAmount = (value: string): void => {
    amount.value = value
    clear('amount')
  }
  const setAccount = (id: string): void => {
    account.value = id
    clear('account_id')
  }

  return {...core, amount, account, digits, currencyMark, accounts, operationLabel, accountLabel, emptyLabel, setAmount, setAccount}
}
