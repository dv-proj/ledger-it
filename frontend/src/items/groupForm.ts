import {computed, ref} from 'vue'
import {ExpenseOnPurchase, type ItemGroup} from '@/api/gen/itemgroup'
import {itemGroupService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {accountFieldValue, accountInputId, inheritedHint, useAccountChoices} from '@/accounts/accountField'
import {parentCandidates} from '@/accounts/accountForm'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fullCodeText, groupOptions} from './groupOptions'

export type ItemGroupFieldName = 'parent' | 'code' | 'name' | 'defaultAccount' | 'expenseOnPurchase' | 'expenseAccount' | 'incomeAccount' | 'costAccount'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, ItemGroupFieldName> = {parent_id: 'parent', code: 'code', name: 'name', default_account_id: 'defaultAccount', expense_on_purchase: 'expenseOnPurchase', expense_account_id: 'expenseAccount', income_account_id: 'incomeAccount', cost_account_id: 'costAccount'}

/** Ограничение ввода кода: разделитель '~' в сегменте недопустим (остальное проверяет backend). */
export const limitGroupCode = (text: string): string => text.replaceAll('~', '')

// Значение признака "сразу в расход" в форме: inherit - не задан (наследуется)
export type ExpenseFlag = 'inherit' | 'yes' | 'no'

const flagOf = (v: ExpenseOnPurchase | undefined): ExpenseFlag =>
  v === ExpenseOnPurchase.EXPENSE_ON_PURCHASE_YES ? 'yes' : v === ExpenseOnPurchase.EXPENSE_ON_PURCHASE_NO ? 'no' : 'inherit'
const enumOf = (v: ExpenseFlag): ExpenseOnPurchase =>
  v === 'yes' ? ExpenseOnPurchase.EXPENSE_ON_PURCHASE_YES : v === 'no' ? ExpenseOnPurchase.EXPENSE_ON_PURCHASE_NO : ExpenseOnPurchase.EXPENSE_ON_PURCHASE_UNSPECIFIED

export interface ItemGroupFormInit {
  group?: ItemGroup
  // Родитель новой группы; '0' - верхний уровень
  parentId?: string
}

// Состояние и отправка формы группы номенклатуры (создание, если group не задана); без привязки к компоненту
export function useItemGroupForm(init: ItemGroupFormInit, groups: () => readonly ItemGroup[]) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const edited = init.group
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  // Родитель - любая группа, кроме редактируемой и ее потомков (иначе получился бы цикл)
  const candidates = computed(() => parentCandidates(groups(), edited?.id))
  const parentOptions = computed(() => [
    {value: '0', label: tr('item_groups.parent.top'), level: 0},
    ...groupOptions(candidates.value, shell.codeSeparator.value),
  ])

  const parentValue = ref(edited ? edited.parent_id || '0' : (init.parentId || '0'))
  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const accountValue = ref(accountFieldValue(edited?.default_account))
  // Признак "сразу в расход": три состояния (наследовать / да / нет), в форме - значение enum как строка для <select>
  const expenseFlagValue = ref<ExpenseFlag>(flagOf(edited?.expense_on_purchase))
  const expenseAccountValue = ref(accountFieldValue(edited?.expense_account))
  const incomeAccountValue = ref(accountFieldValue(edited?.income_account))
  const costAccountValue = ref(accountFieldValue(edited?.cost_account))
  const busy = ref(false)
  const {options: accountChoices, reload: reloadAccounts} = useAccountChoices(() => shell.codeSeparator.value)

  // Полный код только для чтения: код родителя и сегмент (окончательный полный код назначает backend)
  const fullCode = computed(() => {
    const segment = codeValue.value.trim()
    const parent = groups().find((g) => g.id === parentValue.value)
    return parent ? `${fullCodeText(parent.full_code, shell.codeSeparator.value)}${shell.codeSeparator.value}${segment}` : segment
  })

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const parent = editable(parentValue, 'parent')
  const code = editable(codeValue, 'code', limitGroupCode)
  const name = editable(nameValue, 'name')
  const defaultAccount = editable(accountValue, 'defaultAccount')
  const expenseFlag = editable(expenseFlagValue, 'expenseOnPurchase')
  const expenseAccount = editable(expenseAccountValue, 'expenseAccount')
  const incomeAccount = editable(incomeAccountValue, 'incomeAccount')
  const costAccount = editable(costAccountValue, 'costAccount')
  const accountHint = computed(() => inheritedHint(accountValue.value, edited?.default_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.default_account.inherited', {code})))
  // Действующее значение признака показывается, пока выбрано "наследовать"
  const expenseFlagHint = computed(() =>
    expenseFlagValue.value === 'inherit' && edited ? tr('item_groups.expense_on_purchase.effective', {value: tr(edited.expense_on_purchase_effective ? 'item_groups.expense_on_purchase.yes' : 'item_groups.expense_on_purchase.no')}) : undefined)
  const expenseAccountHint = computed(() => inheritedHint(expenseAccountValue.value, edited?.expense_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.expense_account.inherited', {code})))
  const incomeAccountHint = computed(() => inheritedHint(incomeAccountValue.value, edited?.income_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.income_account.inherited', {code})))
  const costAccountHint = computed(() => inheritedHint(costAccountValue.value, edited?.cost_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.cost_account.inherited', {code})))

  // id сохраненной группы или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {parent_id: parentValue.value, code: codeValue.value.trim(), name: nameValue.value.trim(), default_account_id: accountInputId(accountValue.value),
        expense_on_purchase: enumOf(expenseFlagValue.value), expense_account_id: accountInputId(expenseAccountValue.value), income_account_id: accountInputId(incomeAccountValue.value), cost_account_id: accountInputId(costAccountValue.value)}
      const result = edited
        ? await itemGroupService.updateItemGroup({id: edited.id, item_group: input})
        : await itemGroupService.createItemGroup(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('itemGroups')
      return result.violations.length > 0 ? undefined : (result.item_group?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {parent, code, name, defaultAccount, expenseFlag, expenseAccount, incomeAccount, costAccount, expenseFlagHint, expenseAccountHint, incomeAccountHint, costAccountHint, accountChoices, reloadAccounts, accountHint, fullCode, parentOptions, busy, errors, generalError, tr, clear, submit}
}
