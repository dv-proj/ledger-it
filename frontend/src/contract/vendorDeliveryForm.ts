import {computed, ref} from 'vue'
import type {Contract, ContractBatch, ContractBatchResult, ContractVendorDeliveryInput} from '@/api/gen/contract'
import {contractService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {minorText, refId} from '@/docform/fields'
import {useDocReferences} from '@/docform/refs'
import {parseScaled} from '@/format/scaled'
import {useShell} from '@/shell/store'
import {useContractAccounts} from './accounts'
import {contractMoney, type OperationCopy, useOperationCore} from './operationForm'
import {useVendorLines} from './vendorLines'

export type VendorDeliveryField = 'location_id' | 'account_id' | 'amount'
// Соответствие поля нарушения (backend) полю формы; строки (lines[i].поле) - у таблицы строк, остальные (id, lines) - общие сообщения
const FIELD_MAP: Record<string, VendorDeliveryField | 'date_time'> = {date_time: 'date_time', location_id: 'location_id', account_id: 'account_id', amount: 'amount'}

/**
 * Форма «Поставки» по договору с поставщиком: дата-время, склад получения (по умолчанию склад договора), счет оплаты (у новой - из
 * GetVendorDefaults), сумма оплаты, строки ТМЦ (у новой - из шаблона договора), примечание. Сумма оплаты следует за суммой строк, пока
 * пользователь не изменит ее сам (0 - отложенная оплата). Правила проверки живут на backend.
 */
export function useVendorDeliveryForm(contract: Contract, batch?: ContractBatch, copy?: OperationCopy) {
  const shell = useShell()
  const dialogs = useDialogs()
  const separator = (): string => shell.decimalSeparator.value
  const {denom, digits, mark: currencyMark} = contractMoney(contract)

  const location = ref('')
  const account = ref('')
  // Сумма оплаты, введенная пользователем; пока manualAmount = false, сумма оплаты - сумма строк
  const amountInput = ref('')
  const manualAmount = ref(false)
  let accountEdited = false

  const accounts = useContractAccounts()
  const accountChoices = computed(() => accounts.choicesIn(contract.currency?.id ?? ''))
  const refs = useDocReferences()

  const core = useOperationCore<VendorDeliveryField>({
    batch,
    fieldMap: FIELD_MAP,
    fill: (b) => {
      refs.seedLocation(b.location)
      location.value = refId(b.location)
      accounts.seed(b.account)
      account.value = refId(b.account)
      lines.load(b.vendor_lines)
      // Сумма, совпадающая с суммой строк, продолжает за ней следовать
      manualAmount.value = b.amount !== lines.sumMinor.value
      amountInput.value = minorText(b.amount, denom, separator())
    },
    save: (current, date_time): Promise<ContractBatchResult> => {
      const delivery: ContractVendorDeliveryInput = {
        date_time, note: core.note.value, location_id: location.value || '0', account_id: account.value || '0', amount: parseScaled(amount.value, denom, separator()),
        lines: lines.input(),
      }
      return current
        ? contractService.updateVendorDelivery({id: current.id, delivery})
        : contractService.createVendorDelivery({contract_id: contract.id, delivery})
    },
  })
  const {tr, clear, viewOnly} = core

  const lines = useVendorLines({items: refs, currency: () => contract.currency, prefix: 'lines', violations: core.violations, tr, editable: () => !viewOnly.value})
  // Общие сообщения: нарушения без поля формы и не по строкам
  const generalError = computed(() => core.violations.value.filter((v) => !(v.field in FIELD_MAP) && !lines.owns(v)).map(lines.text).join(' '))

  // Сумма оплаты в поле: введенная пользователем или сумма строк
  const amount = computed(() => (manualAmount.value ? amountInput.value : minorText(lines.sumMinor.value, denom, separator())))

  // Значения по умолчанию новой операции: счет оплаты последней поставки или платежа
  async function loadDefaults(): Promise<void> {
    try {
      const d = await contractService.getVendorDefaults({id: contract.id})
      if (!accountEdited && account.value === '' && d.payment_account && d.payment_account.id !== '0') {
        accounts.seed(d.payment_account)
        account.value = d.payment_account.id
      }
    } catch (err) {
      dialogs.showError(err)
    }
  }

  if (batch) core.load(batch)
  else if (copy) core.copy(copy)
  else {
    // Новая поставка: склад договора и строки шаблона
    const v = contract.vendor
    refs.seedLocation(v?.location)
    location.value = refId(v?.location)
    lines.load(v?.template ?? [])
    void loadDefaults()
  }
  void Promise.all([accounts.load(), refs.loadLocations(), refs.loadItems()])

  const setLocation = (id: string): void => {
    location.value = id
    clear('location_id')
  }
  const setAccount = (id: string): void => {
    account.value = id
    accountEdited = true
    clear('account_id')
  }
  const setAmount = (value: string): void => {
    amountInput.value = value
    manualAmount.value = true
    clear('amount')
  }

  const accountText = computed(() => (account.value ? accounts.text(account.value) : tr('picker.not_set')))
  const locationText = computed(() => refs.locationText(location.value))
  const locationAccountText = computed(() => refs.locationAccountText(location.value))

  return {
    ...core, generalError, location, account, amount, manualAmount, digits, currencyMark, accounts, accountChoices, refs, lines,
    accountText, locationText, locationAccountText, setLocation, setAccount, setAmount,
  }
}
