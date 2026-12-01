import {computed, onMounted, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountRef} from '@/api/gen/common'
import {accountService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {accountOptions} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import {fullCodeText} from '@/items/groupOptions'

/** Идентификатор счета в поле формы: '' - не задан (на backend уходит "0"). */
export const accountFieldValue = (ref: AccountRef | undefined): string => (ref && ref.id !== '0' ? ref.id : '')

/** Счет из поля формы -> значение запроса: пустой счет уходит как "0". */
export const accountInputId = (value: string): string => (value === '' ? '0' : value)

// Какие счета предлагать: allowVirtual - виртуальные (счета итога) тоже, например счета расходов, дохода и себестоимости группы номенклатуры
export interface AccountFieldFilter {
  allowVirtual?: boolean
}

/**
 * Варианты для PickerSelect: значение - id счета, подпись - полный код, пояснение - название; торговые счета скрыты, виртуальные - если
 * не разрешены (предварительный фильтр, правило проверяет backend).
 */
export function accountFieldOptions(accounts: readonly Account[], separator: string, filter: AccountFieldFilter = {}): PickerOption[] {
  return accountOptions(accounts, separator)
    .filter((o) => (filter.allowVirtual || !o.isVirtual) && !o.isTrading)
    .map((o) => ({value: o.id, level: o.level, label: o.code, detail: o.name}))
}

/** Текст подсказки «унаследовано»: пусто, если свое значение задано или унаследованного нет. */
export function inheritedHint(own: string, effective: AccountRef | undefined, separator: string, text: (code: string) => string): string | undefined {
  const code = accountFieldValue(effective)
  return own === '' && code !== '' && effective ? text(fullCodeText(effective.full_code, separator)) : undefined
}

// Список счетов для поля выбора счета: загружается при открытии диалога
export function useAccountChoices(separator: () => string, filter: AccountFieldFilter = {}) {
  const dialogs = useDialogs()
  const accounts = ref<Account[]>([])
  const options = computed(() => accountFieldOptions(accounts.value, separator(), filter))
  // Перечитывает счета (после окна справочника: в нем могли что-то изменить)
  const reload = reloadOnRevision(['accounts', 'currencies'], async (): Promise<void> => {
    try {
      accounts.value = (await accountService.listAccounts({})).accounts
    } catch (err) {
      dialogs.showError(err)
    }
  })
  onMounted(reload)
  return {options, reload}
}
