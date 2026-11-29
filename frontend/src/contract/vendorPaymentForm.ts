import {computed, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractVendorPaymentInput} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {minorText, refId} from '@/docform/fields'
import {parseScaled} from '@/format/scaled'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {contractMoney, type OperationCopy, useOperationCore} from './operationForm'
import type {VendorPaymentOperationId} from './operationRows'

export type VendorPaymentField = 'amount' | 'account_id'
// Соответствие поля нарушения (backend) полю формы; остальные (id) - общие сообщения
const FIELD_MAP: Record<string, VendorPaymentField | 'date_time'> = {date_time: 'date_time', amount: 'amount', account_id: 'account_id'}

/**
 * Форма «Платежа» поставщику или «Возврата средств» от него по договору с поставщиком: дата-время, сумма, счет (списания у платежа,
 * зачисления у возврата; в валюте договора), примечание. У новой операции (не копии) сумма и счет подставляются из GetVendorDefaults:
 * у платежа - долг, у возврата - аванс; счет - счет оплаты последней поставки или платежа. Правила проверки живут на backend.
 */
export function useVendorPaymentForm(contract: Contract, operation: VendorPaymentOperationId, batch?: ContractBatch, copy?: OperationCopy) {
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)

  const amount = ref('')
  const account = ref('')
  // Пользователь уже правил поле: значение по умолчанию его не затирает
  let amountEdited = false
  let accountEdited = false

  const accounts = useContractAccounts()
  const accountChoices = computed(() => accounts.choicesIn(contract.currency?.id ?? ''))

  const core = useOperationCore<VendorPaymentField>({
    batch,
    fieldMap: FIELD_MAP,
    fill: (b) => {
      amount.value = minorText(b.amount, denom, separator())
      accounts.seed(b.account)
      account.value = refId(b.account)
    },
    save: (current, date_time): Promise<ContractBatchResult> => {
      const input: ContractVendorPaymentInput = {date_time, note: core.note.value, account_id: account.value || '0', amount: parseScaled(amount.value, denom, separator())}
      return current
        ? contractService.updateVendorPayment({id: current.id, payment: input})
        : contractService.createVendorPayment({contract_id: contract.id, operation_id: operation, payment: input})
    },
  })
  const {tr, clear} = core

  // Значения по умолчанию новой операции: сумма долга (платеж) или аванса (возврат) и счет оплаты
  async function loadDefaults(): Promise<void> {
    try {
      const d = await contractService.getVendorDefaults({id: contract.id})
      const sum = operation === 'refund' ? d.advance : d.debt
      if (!amountEdited && amount.value === '') amount.value = minorText(sum, denom, separator())
      if (!accountEdited && account.value === '' && d.payment_account && d.payment_account.id !== '0') {
        accounts.seed(d.payment_account)
        account.value = d.payment_account.id
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  const accountText = computed(() => (account.value ? accounts.text(account.value) : tr('picker.not_set')))

  if (batch) core.load(batch)
  else if (copy) core.copy(copy)
  else void loadDefaults()
  void accounts.load()

  const setAmount = (value: string): void => {
    amount.value = value
    amountEdited = true
    clear('amount')
  }
  const setAccount = (id: string): void => {
    account.value = id
    accountEdited = true
    clear('account_id')
  }

  return {...core, operation, amount, account, digits, currencyMark, accounts, accountChoices, accountText, setAmount, setAccount}
}
