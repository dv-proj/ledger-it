import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountRef} from '@/api/gen/common'
import {accountService} from '@/api/rpc'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountOptions} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {useShell} from '@/shell/store'

// Счета для полей договора и его операций: только счета валюты договора (предварительный фильтр; правило проверяет backend).
// Счета, уже стоящие в договоре или операции (seed), остаются видны, даже если не прошли фильтр или справочник еще не загружен
export function useContractAccounts(currencyId: () => string | undefined) {
  const shell = useShell()
  const dialogs = useDialogs()
  const accounts = ref<Account[]>([])
  const seeded = ref<PickerOption[]>([])

  const seed = (a: AccountRef | undefined): void => {
    if (!a || a.id === '0' || seeded.value.some((o) => o.value === a.id)) return
    seeded.value = [...seeded.value, {value: a.id, label: counterpartyCode(a.full_code, shell.codeSeparator.value), detail: a.name}]
  }

  const choices = computed<PickerOption[]>(() => {
    const currency = currencyId()
    const sameCurrency = new Set(accountOptions(accounts.value, shell.codeSeparator.value).filter((o) => o.currency?.id === currency).map((o) => o.id))
    const list = accountFieldOptions(accounts.value, shell.codeSeparator.value).filter((o) => sameCurrency.has(o.value))
    return [...list, ...seeded.value.filter((s) => !list.some((o) => o.value === s.value))]
  })

  // Текст счета «код название» для просмотра и подсказок
  const text = (id: string): string => {
    const o = choices.value.find((c) => c.value === id) ?? seeded.value.find((c) => c.value === id)
    return o ? [o.label, o.detail].filter(Boolean).join(' ') : ''
  }

  async function load(): Promise<void> {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  }

  return {accounts, choices, seed, text, load}
}
