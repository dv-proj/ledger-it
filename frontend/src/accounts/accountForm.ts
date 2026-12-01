import {computed, ref} from 'vue'
import {currencyOption} from '@/format/refs'
import {type Account, InheritedFlag} from '@/api/gen/account'
import {type Currency} from '@/api/gen/common'
import {type AnalyticSet} from '@/api/gen/analytic'
import {accountService, databaseService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useEnums} from '@/enums/store'
import {useShell} from '@/shell/store'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {ANALYTIC_SET_REVISIONS, analyticSetChoices, analyticSetCode, analyticSetOptions as toAnalyticSetOptions, findAnalyticSet, listAllAnalyticSets} from '@/analytics/setOptions'
import type {TreeNode} from './tree'

export type AccountFieldName = 'parent' | 'code' | 'name' | 'currency' | 'kind' | 'moneyAccount' | 'defaultAnalyticSet' | 'virtual'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, AccountFieldName> = {parent_id: 'parent', code: 'code', name: 'name', currency_id: 'currency', kind_id: 'kind', money_account: 'moneyAccount', default_analytic_set_id: 'defaultAnalyticSet', is_virtual: 'virtual'}

// id родителя, которого нет ни у одного счета: backend ответит нарушением error.account_parent_unknown
export const UNKNOWN_PARENT_ID = '-1'

// id набора аналитик, которого нет: backend ответит нарушением error.account_default_analytic_set_unknown
export const UNKNOWN_ANALYTIC_SET_ID = '-1'

export const isTopId = (id: string): boolean => id === '' || id === '0'

/** Ограничение ввода кода счета: разделитель '~' в сегменте недопустим (остальное проверяет backend). */
export const limitAccountCode = (text: string): string => text.replaceAll('~', '')

/** id счета и всех его потомков (по parent_id, порядок списка не важен). */
export function subtreeIds(accounts: readonly TreeNode[], id: string): Set<string> {
  const result = new Set<string>([id])
  let grew = true
  while (grew) {
    grew = false
    for (const a of accounts) {
      if (!result.has(a.id) && result.has(a.parent_id)) {
        result.add(a.id)
        grew = true
      }
    }
  }
  return result
}

/** Возможные родители: все счета, кроме редактируемого и его потомков (иначе получился бы цикл). */
export function parentCandidates<T extends TreeNode>(accounts: readonly T[], editedId?: string): T[] {
  if (!editedId) return [...accounts]
  const excluded = subtreeIds(accounts, editedId)
  return accounts.filter((a) => !excluded.has(a.id))
}

/** Родитель по умолчанию для нового элемента иерархического справочника: выбранный элемент (ничего не выбрано - верхний уровень); меняется в диалоге. */
export function defaultParentId(selected: Pick<TreeNode, 'id'> | undefined): string {
  return selected ? selected.id : '0'
}

/** Вид счета: у потомка он только читается и равен виду родителя, у счета верхнего уровня выбирается. */
export function kindRule(parent: Account | undefined, chosenKindId: string): { editable: boolean; kindId: string } {
  return parent ? {editable: false, kindId: parent.kind_id} : {editable: true, kindId: chosenKindId}
}

/** Вариант выбора наследуемого признака счета. */
export interface FlagOption {
  value: InheritedFlag
  label: string
  disabled: boolean
}

/** Варианты наследуемого признака: «Наследовать (сейчас: …)» с действующим значением родителя, «Да», «Нет». */
export function inheritedFlagOptions(tr: (key: string, params?: MessageParams) => string, inherited: boolean, yesDisabled = false): FlagOption[] {
  return [
    {value: InheritedFlag.INHERITED_FLAG_UNSPECIFIED, label: tr('accounts.flag.inherit_now', {value: tr(inherited ? 'accounts.flag.yes' : 'accounts.flag.no')}), disabled: false},
    {value: InheritedFlag.INHERITED_FLAG_YES, label: tr('accounts.flag.yes'), disabled: yesDisabled},
    {value: InheritedFlag.INHERITED_FLAG_NO, label: tr('accounts.flag.no'), disabled: false},
  ]
}

export interface AccountFormInit {
  account?: Account
  // Родитель и начальные значения нового счета
  parentId?: string
  currencyId?: string
  kindId?: string
}

// Состояние и отправка формы счета (создание, если account не задан); без привязки к компоненту
export function useAccountForm(init: AccountFormInit, accounts: () => readonly Account[]) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const edited = init.account
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const candidates = computed(() => parentCandidates(accounts(), edited?.id))
  const topLabel = computed(() => tr('accounts.parent.top'))

  // Полный код кандидата (сегменты предков через разделитель БД)
  const codeById = computed(() => {
    const codes = new Map<string, string>()
    for (const a of accounts()) {
      const parent = isTopId(a.parent_id) ? undefined : codes.get(a.parent_id)
      codes.set(a.id, parent === undefined ? a.code : `${parent}${shell.codeSeparator.value}${a.code}`)
    }
    return codes
  })
  const parentOptions = computed<PickerOption[]>(() => [
    {value: topLabel.value, label: topLabel.value, level: 0},
    ...candidates.value.map((a) => {
      const code = codeById.value.get(a.id) ?? a.code
      return {value: code, level: a.level, label: code, detail: a.name}
    }),
  ])

  const initialParentId = edited ? edited.parent_id : (init.parentId ?? '0')
  const parentText = ref(isTopId(initialParentId) ? topLabel.value : (codeById.value.get(initialParentId) ?? ''))
  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const currencyValue = ref(edited?.currency?.id ?? init.currencyId ?? '')
  const kindValue = ref(edited?.kind_id ?? init.kindId ?? '')
  const virtualValue = ref(edited?.is_virtual ?? false)
  const moneyValue = ref<InheritedFlag>(edited?.money_account ?? InheritedFlag.INHERITED_FLAG_UNSPECIFIED)
  const analyticSets = ref<AnalyticSet[]>([])
  const defaultAnalyticSetValue = ref(edited?.default_analytic_set && edited.default_analytic_set.id !== '0' ? analyticSetCode(edited.default_analytic_set.code, shell.codeSeparator.value) : '')
  const currencies = ref<Currency[]>([])
  const busy = ref(false)

  // Выбранный родитель: undefined - верхний уровень; неизвестный текст - UNKNOWN_PARENT_ID
  const parentId = computed(() => {
    const text = parentText.value.trim()
    if (text === '' || text === topLabel.value) return '0'
    const found = candidates.value.find((a) => (codeById.value.get(a.id) ?? '').toLowerCase() === text.toLowerCase())
    return found ? found.id : UNKNOWN_PARENT_ID
  })
  // Выбор в окне счетов: родителем становится только допустимый кандидат, иначе выбор игнорируется
  function selectParent(id: string): void {
    const found = candidates.value.find((a) => a.id === id)
    if (found) parentText.value = codeById.value.get(found.id) ?? found.code
  }
  const parent = computed(() => accounts().find((a) => a.id === parentId.value))
  // Признак «виртуальный»: у счета верхнего уровня всегда установлен и не снимается; у торгового счета не меняется
  const virtualLocked = computed(() => parentId.value === '0' || !!edited?.is_trading)
  const virtualChecked = computed({
    get: () => parentId.value === '0' || virtualValue.value,
    set: (v: boolean) => { virtualValue.value = v },
  })

  const enums = useEnums()
  // Виды счетов - из кэша справочников; по умолчанию первый вид в каноническом порядке
  const kinds = computed(() => enums.kinds.value)
  if (!kindValue.value) kindValue.value = kinds.value[0]?.id ?? ''
  const kind = computed(() => kindRule(parent.value, kindValue.value))
  const kindName = computed(() => enums.kindName(parent.value ? parent.value.kind_id : kindValue.value))

  // Блокировки: правила на стороне backend, здесь только удобство
  const currencyLocked = computed(() => !!edited && (edited.has_operations || edited.is_trading))
  const tradingLocked = computed(() => !!edited?.is_trading)
  // Признак «денежный счет»: «Наследовать» показывает действующее значение родителя
  const moneyOptions = computed(() => inheritedFlagOptions(tr, parent.value?.money_account_effective ?? false))

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const parentField = editable(parentText, 'parent')
  const code = editable(codeValue, 'code', limitAccountCode)
  const name = editable(nameValue, 'name')
  const currency = editable(currencyValue, 'currency')
  const kindField = editable(kindValue, 'kind')
  const moneyField = editable(moneyValue, 'moneyAccount')

  const defaultAnalyticSetField = editable(defaultAnalyticSetValue, 'defaultAnalyticSet')
  const analyticSetOpts = computed(() => toAnalyticSetOptions(analyticSets.value, shell.codeSeparator.value))
  const defaultAnalyticSetChoices = computed(() => analyticSetChoices(analyticSetOpts.value))
  // Что даст пустое значение: действующий набор аналитик родителя (по данным API); у счета верхнего уровня - «нет»
  const defaultAnalyticSetHint = computed(() => {
    if (defaultAnalyticSetValue.value.trim() !== '') return undefined
    const inherited = parent.value?.default_analytic_set_effective
    const value = inherited && inherited.id !== '0'
      ? `${analyticSetCode(inherited.code, shell.codeSeparator.value)} ${inherited.name}`
      : tr('accounts.default_analytic_set.none')
    return tr('accounts.default_analytic_set.inherit_now', {value})
  })
  // id набора аналитик по умолчанию: '0' - не задан; неизвестный текст - UNKNOWN_ANALYTIC_SET_ID
  const defaultAnalyticSetId = computed(() => {
    const text = defaultAnalyticSetValue.value.trim()
    return text === '' ? '0' : (findAnalyticSet(analyticSetOpts.value, text)?.id ?? UNKNOWN_ANALYTIC_SET_ID)
  })

  const currencyOptions = computed<PickerOption[]>(() => currencies.value.map(currencyOption))

  const loadCurrencies = reloadOnRevision('currencies', async (): Promise<void> => {
    try {
      currencies.value = (await databaseService.listDatabaseCurrencies({})).currencies
    } catch (err) {
      dialogs.showError(err)
    }
  })

  const loadAnalyticSets = reloadOnRevision(ANALYTIC_SET_REVISIONS, async (): Promise<void> => {
    try {
      analyticSets.value = await listAllAnalyticSets()
    } catch (err) {
      dialogs.showError(err)
    }
  })

  // Набор, выбранный в окне справочника (список уже перечитан), становится набором по умолчанию
  function selectAnalyticSet(id: string): void {
    const found = analyticSetOpts.value.find((o) => o.id === id)
    if (found) defaultAnalyticSetField.value = found.code
  }

  // id сохраненного счета или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {
        parent_id: parentId.value,
        code: codeValue.value.trim(),
        name: nameValue.value.trim(),
        currency_id: currencyValue.value.trim(),
        kind_id: kind.value.kindId,
        money_account: moneyValue.value,
        is_virtual: virtualChecked.value,
        default_analytic_set_id: defaultAnalyticSetId.value,
      }
      const result = edited
        ? await accountService.updateAccount({id: edited.id, account: input})
        : await accountService.createAccount(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('accounts')
      return result.violations.length > 0 ? undefined : (result.account?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {
    parent: parentField, code, name, currency, kindField, moneyField, moneyOptions, virtualChecked, virtualLocked, defaultAnalyticSetField, defaultAnalyticSetChoices, defaultAnalyticSetHint, kind, kindName, kinds, parentOptions, currencyOptions,
    currencyLocked, tradingLocked, busy, errors, generalError, tr, clear, loadCurrencies, loadAnalyticSets, selectAnalyticSet, selectParent, analyticSets, submit,
  }
}
