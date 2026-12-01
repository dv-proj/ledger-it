import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountRef} from '@/api/gen/common'
import {accountService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {accountOptions, optionLabel} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {fullCodeText} from '@/items/groupOptions'
import {useShell} from '@/shell/store'

// Счета для полей договора и его операций: все счета без фильтра по валюте (в пояснении - название и валюта счета); согласованность
// с договором проверяет backend. Виртуальные и торговые счета скрыты (в договоре и его операциях их хранить нельзя).
// Счета, уже стоящие в договоре или операции (seed), видны, даже если справочник еще не загружен
export function useContractAccounts() {
  const shell = useShell()
  const dialogs = useDialogs()
  const accounts = ref<Account[]>([])
  const seeded = ref<PickerOption[]>([])

  const seed = (a: AccountRef | undefined): void => {
    if (!a || a.id === '0' || seeded.value.some((o) => o.value === a.id)) return
    seeded.value = [...seeded.value, {value: a.id, label: fullCodeText(a.full_code, shell.codeSeparator.value), detail: a.name}]
  }

  const options = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  const choices = computed<PickerOption[]>(() => {
    const list = options.value
      .filter((o) => !o.isVirtual && !o.isTrading)
      .map((o) => ({value: o.id, level: o.level, label: o.code, detail: optionLabel(o)}))
    return [...list, ...seeded.value.filter((s) => !list.some((o) => o.value === s.value))]
  })

  // Счета в валюте договора (договор с поставщиком): пока валюта не выбрана - все; уже стоящие счета (seed) видны всегда
  const choicesIn = (currencyId: string): PickerOption[] => {
    if (!currencyId) return choices.value
    const other = new Set(options.value.filter((o) => o.currency && o.currency.id !== currencyId).map((o) => o.id))
    return choices.value.filter((c) => !other.has(c.value) || seeded.value.some((s) => s.value === c.value))
  }

  // Текст счета «код название» для просмотра и подсказок
  const text = (id: string): string => {
    const a = options.value.find((o) => o.id === id)
    const o = a ? {label: a.code, detail: a.name} : seeded.value.find((c) => c.value === id)
    return o ? [o.label, o.detail].filter(Boolean).join(' ') : ''
  }

  // Справочник перечитывается и при смене ревизии счетов или валют
  const load = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })

  return {accounts, choices, choicesIn, seed, text, load}
}
