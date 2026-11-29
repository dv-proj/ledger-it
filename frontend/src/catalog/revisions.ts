import {reactive, watch} from 'vue'

// Справочники, изменения которых отслеживаются ревизиями
export type RevKind = 'currencies' | 'counterparties' | 'units' | 'locations' | 'itemGroups' | 'items' | 'accounts' | 'salaryAccounts' | 'rates' | 'analytics' | 'analyticValues'

// Ревизии справочников: каждое успешное создание, изменение или удаление записи увеличивает ревизию своего справочника.
// Кэшированные списки (окна справочников, варианты выбора в формах и фильтрах) перечитываются, когда ревизия сменилась
const revisions = reactive<Record<RevKind, number>>({
  currencies: 0, counterparties: 0, units: 0, locations: 0, itemGroups: 0, items: 0, accounts: 0, salaryAccounts: 0, rates: 0, analytics: 0, analyticValues: 0,
})

/** Отмечает изменение справочников: подписанные списки перечитаются. */
export function bumpRevision(...kinds: RevKind[]): void {
  for (const kind of kinds) revisions[kind]++
}

/** Текущая ревизия справочника. */
export const revisionOf = (kind: RevKind): number => revisions[kind]

// Для тестов: сбрасывает ревизии
export function resetRevisions(): void {
  for (const kind of Object.keys(revisions) as RevKind[]) revisions[kind] = 0
}

/**
 * Подписывает загрузку на ревизии справочников и возвращает ее обертку. Обертка запоминает ревизии, с которыми начата загрузка;
 * при смене ревизии загрузка повторяется (без аргумента), если после смены ее еще никто не запускал. Так собственная перезагрузка
 * окна после сохранения (с выбором новой записи) не дублируется и не перебивается. Вызывать в setup компонента или в composable,
 * вызванном из него: подписка снимается вместе с компонентом.
 */
export function reloadOnRevision<P, R>(kinds: RevKind | readonly RevKind[], load: (arg?: P) => R): (arg?: P) => R {
  const list: readonly RevKind[] = typeof kinds === 'string' ? [kinds] : kinds
  const key = (): string => list.map((kind) => revisions[kind]).join(',')
  let seen = key()
  const tracked = (arg?: P): R => {
    seen = key()
    return load(arg)
  }
  watch(key, (now) => {
    if (now !== seen) void tracked()
  })
  return tracked
}
