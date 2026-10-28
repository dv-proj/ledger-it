// Кэш справочников, которые показывают диалоги (единицы учёта, склады, контрагенты, счета для выбора, значения
// перечислений): справочник загружается через API при первом обращении и дальше берётся из памяти.
// Устаревший кэш обновляется сам:
//   - после успешного вызова метода, меняющего справочник (changedBy), загруженный справочник
//     перечитывается, и data у всех, кто его показывает, обновляется;
//   - при открытии/закрытии БД (db:changed) кэш сбрасывается и загрузится заново при следующем обращении.
// Новый метод API, меняющий справочник, нужно добавить в его changedBy.
import {shallowRef, ShallowRef} from 'vue'
import {EventsOn} from '../../wailsjs/runtime'
import {
  Account, accountApi, Commodity, Counterparty, CounterpartyKind, dictionaryApi, KindItem, onSuccess, SettingItem, settingsApi, Warehouse,
} from './index'

// Совпадает с desktop.EventDBChanged в Go.
const eventDBChanged = 'db:changed'

export interface Cached<T> {
  // data — загруженный справочник (undefined, пока не загружен); реактивное значение для шаблонов.
  readonly data: ShallowRef<T | undefined>

  // get возвращает справочник, загружая его при первом обращении или после сброса. Ошибка загрузки —
  // ApiError (следующий вызов повторит загрузку).
  get(): Promise<T>
}

interface Entry {
  changedBy: Set<string>

  refresh(): void

  reset(): void
}

const all: Entry[] = []

function cached<T>(load: () => Promise<T>, changedBy: string[]): Cached<T> {
  const data = shallowRef<T>()
  let pending: Promise<T> | null = null

  function get(): Promise<T> {
    if (pending) return pending
    const p: Promise<T> = load().then(v => {
      // Ответ сброшенной загрузки (кэш сброшен, пока шёл запрос) не записывается.
      if (pending === p) data.value = v
      return v
    }, e => {
      if (pending === p) pending = null
      throw e
    })
    pending = p
    return p
  }

  all.push({
    changedBy: new Set(changedBy),
    // Перечитывает справочник, только если его уже загружали (иначе он загрузится при обращении).
    refresh() {
      if (!pending) return
      pending = null
      get().catch(() => {})
    },
    reset() {
      pending = null
      data.value = undefined
    },
  })
  return {data, get}
}

onSuccess(method => all.filter(c => c.changedBy.has(method)).forEach(c => c.refresh()))
EventsOn(eventDBChanged, () => all.forEach(c => c.reset()))

const dictionaryChanges = (what: string) => [`Dictionary.Create${what}`, `Dictionary.Update${what}`]

// commodities — единицы учёта (scale нужен для показа сумм, выбор единицы счёта). Все, включая неактивные.
export const commodities = cached<Commodity[]>(
    async () => (await dictionaryApi.listCommodities({kind: '', query: '', active_only: false})).items,
    [...dictionaryChanges('Commodity'), 'System.Init'])

// warehouses — склады.
export const warehouses = cached<Warehouse[]>(
    async () => (await dictionaryApi.listWarehouses({query: '', active_only: false})).items,
    dictionaryChanges('Warehouse'))

// counterparties — контрагенты.
export const counterparties = cached<Counterparty[]>(
    async () => (await dictionaryApi.listCounterparties({kind_id: '0', query: '', active_only: false})).items,
    dictionaryChanges('Counterparty'))

// accounts — плоский список всех счетов (с группами и закрытыми) в порядке дерева, с depth: выбор счёта и группы.
// Код (display_code) зависит от разделителя, поэтому его смена перечитывает список.
export const accounts = cached<Account[]>(
    async () => (await accountApi.list({
      type: '', role: '', commodity_id: '0', counterparty_id: '0', warehouse_id: '0', purpose_kind: '',
      purpose_id: '0', is_auto: undefined, subtree_of: '0', include_closed: true, include_groups: true,
    })).items,
    ['Account.Create', 'Account.Update', 'Account.Move', 'Account.Close', 'Account.Reopen', 'Account.Delete',
      'Settings.Set', 'System.Init', 'Export.ImportChart', ...dictionaryChanges('Commodity'), ...dictionaryChanges('Warehouse'),
      ...dictionaryChanges('Counterparty')])

// kinds — значения справочных таблиц перечислений (типы и роли счетов, виды единиц и контрагентов…) по имени
// таблицы; значения неизменны, пока открыта БД.
const kindCaches = new Map<string, Cached<KindItem[]>>()

export function kinds(table: string): Cached<KindItem[]> {
  let c = kindCaches.get(table)
  if (!c) {
    c = cached<KindItem[]>(async () => (await dictionaryApi.listKinds({table})).items, ['System.Init'])
    kindCaches.set(table, c)
  }
  return c
}

// counterpartyKinds — виды контрагентов (редактируются пользователем) по алфавиту наименования.
export const counterpartyKinds = cached<CounterpartyKind[]>(async () => (await dictionaryApi.listCounterpartyKinds()).items,
    ['System.Init', 'Dictionary.CreateCounterpartyKind', 'Dictionary.UpdateCounterpartyKind', 'Dictionary.DeleteCounterpartyKind'])

// counterpartyKindName — наименование вида контрагента по id (если справочник загружен), иначе пусто.
export function counterpartyKindName(id: string): string {
  return counterpartyKinds.data.value?.find(k => k.id === id)?.name ?? ''
}

// kindName возвращает наименование значения перечисления по коду (если справочник загружен), иначе сам код.
export function kindName(table: string, code: string): string {
  return kinds(table).data.value?.find(k => k.code === code)?.name ?? code
}

// settings — настройки приложения (разделитель кодов, базовая валюта).
export const settings = cached<SettingItem[]>(async () => (await settingsApi.list()).items,
    ['Settings.Set', 'System.Init'])

// commodityOf возвращает единицу учёта по id из загруженного кэша.
export function commodityOf(id: string): Commodity | undefined {
  return commodities.data.value?.find(c => c.id === id)
}

// scaleOf — число знаков после запятой единицы учёта по id (2, пока справочник не загружен).
export function scaleOf(id: string): number {
  return commodityOf(id)?.scale ?? 2
}

// baseScale — число знаков базовой валюты (стоимости в API — в минимальных единицах базовой валюты).
export function baseScale(): number {
  const id = settings.data.value?.find(x => x.key === 'base_commodity_id')?.value
  return id ? scaleOf(id) : 2
}

// baseCode — код базовой валюты из настроек ('' пока справочник не загружен).
export function baseCode(): string {
  const id = settings.data.value?.find(x => x.key === 'base_commodity_id')?.value
  return (id && commodityOf(id)?.code) || ''
}

// loadRefs загружает справочники, нужные для показа сумм и выбора.
export function loadRefs(): Promise<unknown> {
  return Promise.all([commodities.get(), settings.get()])
}
