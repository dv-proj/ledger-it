import {computed, ref} from 'vue'
import {SalaryDirection, type SalaryAccount} from '@/api/gen/contract_salary_account'
import {accountService, contractSalaryAccountService, counterpartyService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {accountFieldOptions} from '@/accounts/accountField'
import type {Account} from '@/api/gen/account'
import type {Counterparty} from '@/api/gen/counterparty'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode, counterpartyOptions} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'

export type SalaryAccountFieldName = 'name' | 'account' | 'direction' | 'counterparty'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, SalaryAccountFieldName> = {name: 'name', account_id: 'account', direction: 'direction', counterparty_id: 'counterparty'}

// Состояние и отправка формы вида начисления/удержания (создание, если edited не задан); без привязки к компоненту
export function useSalaryAccountForm(edited: SalaryAccount | undefined) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const nameValue = ref(edited?.name ?? '')
  // id счета; '' - не выбран
  const accountValue = ref(edited?.account && edited.account.id !== '0' ? edited.account.id : '')
  // id контрагента по умолчанию; '' - не задан
  const counterpartyValue = ref(edited?.counterparty && edited.counterparty.id !== '0' ? edited.counterparty.id : '')
  const directionValue = ref<SalaryDirection>(edited?.direction ?? SalaryDirection.SALARY_DIRECTION_ACCRUAL)
  const busy = ref(false)
  const accounts = ref<Account[]>([])
  const counterparties = ref<Counterparty[]>([])

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const name = editable(nameValue, 'name')
  const account = editable(accountValue, 'account')
  const direction = editable(directionValue, 'direction')
  const counterparty = editable(counterpartyValue, 'counterparty')

  // Затравка выбранным счетом: подпись видна до окончания загрузки списка
  const seeded: PickerOption[] = edited?.account && edited.account.id !== '0'
    ? [{value: edited.account.id, label: edited.account.full_code.split('~').join(shell.codeSeparator.value), detail: edited.account.name}]
    : []
  const accountChoices = computed<PickerOption[]>(() => {
    const list = accountFieldOptions(accounts.value, shell.codeSeparator.value)
    return [...list, ...seeded.filter((s) => !list.some((o) => o.value === s.value))]
  })

  const seededCounterparties: PickerOption[] = edited?.counterparty && edited.counterparty.id !== '0'
    ? [{value: edited.counterparty.id, label: counterpartyCode(edited.counterparty.full_code, shell.codeSeparator.value), detail: edited.counterparty.name}]
    : []
  const counterpartyChoices = computed<PickerOption[]>(() => {
    const list = counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name}))
    return [...list, ...seededCounterparties.filter((s) => !list.some((o) => o.value === s.value))]
  })

  const loadCounterparties = reloadOnRevision('counterparties', async (): Promise<void> => {
    try {
      counterparties.value = (await counterpartyService.listCounterparties({})).counterparties
    } catch (err) {
      dialogs.showError(err)
    }
  })

  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Сохраненный вид или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<SalaryAccount | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {name: nameValue.value.trim(), account_id: accountValue.value || '0', direction: directionValue.value, counterparty_id: counterpartyValue.value || '0'}
      const result = edited
        ? await contractSalaryAccountService.updateSalaryAccount({id: edited.id, salary_account: input})
        : await contractSalaryAccountService.createSalaryAccount(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('salaryAccounts')
      return result.violations.length > 0 ? undefined : (result.salary_account ?? edited)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {name, account, direction, counterparty, accountChoices, counterpartyChoices, loadCounterparties, busy, errors, generalError, tr, clear, loadAccounts, submit}
}
