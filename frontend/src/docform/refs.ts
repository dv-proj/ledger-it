import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/account'
import type {AccountRef, Currency} from '@/api/gen/common'
import type {Counterparty} from '@/api/gen/counterparty'
import type {Location} from '@/api/gen/location'
import {accountFieldOptions} from '@/accounts/accountField'
import {accountService, counterpartyService, itemService, locationService} from '@/api/rpc'
import {reloadOnRevision} from '@/catalog/revisions'
import {accountOptions} from '@/batches/accounts'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {counterpartyCode, counterpartyOptions} from '@/counterparties/options'
import {useDialogs} from '@/dialogs/store'
import {type ItemInfo, itemChoices, itemInfoOf} from '@/items/itemOptions'
import {useShell} from '@/shell/store'

// Счет склада и его валюта
export interface LocationAccount {
  account?: AccountRef
  currency?: Currency
}

/**
 * Справочники форм документов «шапка + строки» (закупки, продажи): списки для PickerSelect, загрузка и «затравка» записями, которые
 * уже стоят в документе (подпись видна и до окончания загрузки). Без привязки к компоненту.
 */
export function useDocReferences() {
  const shell = useShell()
  const dialogs = useDialogs()

  const accounts = ref<Account[]>([])
  const counterparties = ref<Counterparty[]>([])
  const locations = ref<Location[]>([])
  const items = ref<ItemInfo[]>([])
  const seededAccounts = ref<PickerOption[]>([])
  const seededCurrencies = ref(new Map<string, Currency>())
  const seededCounterparties = ref<PickerOption[]>([])
  const seededLocations = ref<PickerOption[]>([])
  // Счет и валюта складов из документа (до загрузки справочника)
  const seededLocationInfo = ref(new Map<string, LocationAccount>())
  const seededItems = ref<ItemInfo[]>([])

  const accountOpts = computed(() => accountOptions(accounts.value, shell.codeSeparator.value))
  const accountChoices = computed<PickerOption[]>(() => {
    const list = accountFieldOptions(accounts.value, shell.codeSeparator.value)
    return [...list, ...seededAccounts.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const currencyOfAccount = (id: string): Currency | undefined =>
    id === '' ? undefined : (accountOpts.value.find((o) => o.id === id)?.currency ?? seededCurrencies.value.get(id))
  const counterpartyChoices = computed<PickerOption[]>(() => {
    const list = counterpartyOptions(counterparties.value, shell.codeSeparator.value).map((o) => ({value: o.id, label: o.code, detail: o.name}))
    return [...list, ...seededCounterparties.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  const locationChoices = computed<PickerOption[]>(() => {
    const list = locations.value.map((l) => ({value: l.id, label: l.code, detail: l.name}))
    return [...list, ...seededLocations.value.filter((s) => !list.some((o) => o.value === s.value))]
  })
  // Счет склада и его валюта (валюта остатков склада); пусто, если склад не выбран или у него нет счета
  const locationAccount = (id: string): LocationAccount => {
    if (id === '') return {}
    const l = locations.value.find((x) => x.id === id)
    if (!l) return seededLocationInfo.value.get(id) ?? {}
    return {account: l.account && l.account.id !== '0' ? l.account : undefined, currency: l.account && l.account.id !== '0' ? l.currency : undefined}
  }
  const currencyOfLocation = (id: string): Currency | undefined => locationAccount(id).currency
  // Текст счета склада: полный код с разделителем БД и название
  const locationAccountText = (id: string): string => {
    const a = locationAccount(id).account
    return a ? `${counterpartyCode(a.full_code, shell.codeSeparator.value)} ${a.name}`.trim() : ''
  }
  const itemInfos = computed(() => {
    const byId = new Map(seededItems.value.map((i) => [i.id, i]))
    for (const i of items.value) byId.set(i.id, i)
    return [...byId.values()]
  })
  const itemInfoById = (id: string): ItemInfo | undefined => itemInfos.value.find((i) => i.id === id)
  const itemChoiceList = computed(() => itemChoices(itemInfos.value, shell.codeSeparator.value))

  // Подписи выбранных значений для режима просмотра
  const labelOf = (choices: readonly PickerOption[], id: string): string => {
    const o = choices.find((c) => c.value === id)
    return o ? [o.label, o.detail].filter(Boolean).join(' ') : ''
  }
  const accountText = (id: string): string => labelOf(accountChoices.value, id)
  const counterpartyText = (id: string): string => labelOf(counterpartyChoices.value, id)
  const locationText = (id: string): string => labelOf(locationChoices.value, id)
  const itemText = (id: string): string => itemChoiceList.value.find((o) => o.value === id)?.label ?? ''

  // --- загрузка ---
  async function guarded(task: () => Promise<void>): Promise<void> {
    try {
      await task()
    } catch (err) {
      dialogs.showError(err)
    }
  }
  const loadAccounts = reloadOnRevision(['accounts', 'currencies'], (): Promise<void> => guarded(async () => void (accounts.value = (await accountService.listAccounts({})).accounts)))
  const loadCounterparties = reloadOnRevision('counterparties', (): Promise<void> => guarded(async () => void (counterparties.value = (await counterpartyService.listCounterparties({})).counterparties)))
  const loadLocations = reloadOnRevision('locations', (): Promise<void> => guarded(async () => void (locations.value = (await locationService.listLocations({})).locations)))
  const loadItems = reloadOnRevision(['items', 'itemGroups', 'units'], (): Promise<void> =>
    guarded(async () => void (items.value = (await itemService.listItems({item_group_id: '0', include_subgroups: true, search: ''})).items.map(itemInfoOf))))
  const loadAll = (): void => void Promise.all([loadAccounts(), loadCounterparties(), loadLocations(), loadItems()])

  // --- затравка записями документа ---
  function seedAccount(a: {id: string; full_code: string; name: string} | undefined, currency: Currency | undefined): void {
    if (!a || a.id === '0') return
    if (currency) seededCurrencies.value = new Map(seededCurrencies.value).set(a.id, currency)
    if (!seededAccounts.value.some((o) => o.value === a.id)) {
      seededAccounts.value = [...seededAccounts.value, {value: a.id, label: counterpartyCode(a.full_code, shell.codeSeparator.value), detail: a.name}]
    }
  }
  // account/currency - счет склада и его валюта из документа (если документ их отдает)
  function seedLocation(l: {id: string; code: string; name: string} | undefined, account?: AccountRef, currency?: Currency): void {
    if (!l || l.id === '0') return
    if (!seededLocations.value.some((o) => o.value === l.id)) seededLocations.value = [...seededLocations.value, {value: l.id, label: l.code, detail: l.name}]
    const known = account && account.id !== '0' ? account : undefined
    if (known || currency) seededLocationInfo.value = new Map(seededLocationInfo.value).set(l.id, {account: known, currency})
  }
  function seedCounterparty(c: {id: string; full_code: string; name: string} | undefined): void {
    if (c && c.id !== '0' && !seededCounterparties.value.some((o) => o.value === c.id)) {
      seededCounterparties.value = [...seededCounterparties.value, {value: c.id, label: counterpartyCode(c.full_code, shell.codeSeparator.value), detail: c.name}]
    }
  }
  function seedItem(info: ItemInfo | undefined): void {
    if (info && !seededItems.value.some((i) => i.id === info.id)) seededItems.value = [...seededItems.value, info]
  }

  return {
    accounts, accountOpts, accountChoices, currencyOfAccount, counterpartyChoices, locationChoices, locationAccount, currencyOfLocation, locationAccountText, itemInfos, itemInfoById, itemChoiceList,
    accountText, counterpartyText, locationText, itemText,
    loadAccounts, loadCounterparties, loadLocations, loadItems, loadAll,
    seedAccount, seedLocation, seedCounterparty, seedItem,
  }
}
