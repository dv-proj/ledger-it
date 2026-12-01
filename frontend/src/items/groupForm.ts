import {computed, ref} from 'vue'
import {ExpenseOnPurchase, type ItemGroup} from '@/api/gen/itemgroup'
import {itemGroupService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {accountFieldValue, accountInputId, inheritedHint, useAccountChoices} from '@/accounts/accountField'
import {parentCandidates} from '@/accounts/accountForm'
import {useDialogs} from '@/dialogs/store'
import {useEnums} from '@/enums/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {fullCodeText, groupOptions} from './groupOptions'

export type ItemGroupFieldName = 'parent' | 'code' | 'name' | 'expenseOnPurchase' | 'expenseAccount' | 'incomeAccount' | 'costAccount' | 'costMethod'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, ItemGroupFieldName> = {parent_id: 'parent', code: 'code', name: 'name', expense_on_purchase: 'expenseOnPurchase', expense_account_id: 'expenseAccount', income_account_id: 'incomeAccount', cost_account_id: 'costAccount', cost_method_id: 'costMethod'}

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
  const enums = useEnums()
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
  // Признак "сразу в расход": три состояния (наследовать / да / нет), в форме - значение enum как строка для <select>
  const expenseFlagValue = ref<ExpenseFlag>(flagOf(edited?.expense_on_purchase))
  const expenseAccountValue = ref(accountFieldValue(edited?.expense_account))
  const incomeAccountValue = ref(accountFieldValue(edited?.income_account))
  const costAccountValue = ref(accountFieldValue(edited?.cost_account))
  // Способ оценки: id строки cost_method; '' - не задан (наследуется)
  const costMethodValue = ref(edited?.cost_method_id ?? '')
  // Варианты способа оценки: «наследовать», затем строки перечисления cost_method в порядке sort_order
  const costMethodOptions = computed(() => [
    {value: '', label: tr('item_groups.cost_method.inherit')},
    ...enums.costMethods.value.map((m) => ({value: m.id, label: m.label})),
  ])
  const busy = ref(false)
  // Счета расходов, дохода и себестоимости могут быть виртуальными (счет итога с субсчетами валют), но не торговыми
  const {options: accountChoices, reload: reloadAccounts} = useAccountChoices(() => shell.codeSeparator.value, {allowVirtual: true})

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
  const expenseFlag = editable(expenseFlagValue, 'expenseOnPurchase')
  const expenseAccount = editable(expenseAccountValue, 'expenseAccount')
  const incomeAccount = editable(incomeAccountValue, 'incomeAccount')
  const costAccount = editable(costAccountValue, 'costAccount')
  const costMethod = editable(costMethodValue, 'costMethod')
  // Действующее значение признака показывается, пока выбрано "наследовать"
  const expenseFlagHint = computed(() =>
    expenseFlagValue.value === 'inherit' && edited ? tr('item_groups.expense_on_purchase.effective', {value: tr(edited.expense_on_purchase_effective ? 'item_groups.expense_on_purchase.yes' : 'item_groups.expense_on_purchase.no')}) : undefined)
  // Действующий способ оценки показывается, пока выбрано "наследовать"
  const costMethodHint = computed(() =>
    costMethodValue.value === '' && edited?.cost_method_effective_id ? tr('item_groups.cost_method.effective', {value: enums.costMethodLabel(edited.cost_method_effective_id)}) : undefined)
  const expenseAccountHint = computed(() => inheritedHint(expenseAccountValue.value, edited?.expense_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.expense_account.inherited', {code})))
  const incomeAccountHint = computed(() => inheritedHint(incomeAccountValue.value, edited?.income_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.income_account.inherited', {code})))
  const costAccountHint = computed(() => inheritedHint(costAccountValue.value, edited?.cost_account_effective, shell.codeSeparator.value, (code) => tr('item_groups.cost_account.inherited', {code})))

  // id сохраненной группы или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {parent_id: parentValue.value, code: codeValue.value.trim(), name: nameValue.value.trim(),
        expense_on_purchase: enumOf(expenseFlagValue.value), expense_account_id: accountInputId(expenseAccountValue.value), income_account_id: accountInputId(incomeAccountValue.value), cost_account_id: accountInputId(costAccountValue.value), cost_method_id: costMethodValue.value}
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

  return {parent, code, name, expenseFlag, expenseAccount, incomeAccount, costAccount, costMethod, costMethodOptions, costMethodHint, expenseFlagHint, expenseAccountHint, incomeAccountHint, costAccountHint, accountChoices, reloadAccounts, fullCode, parentOptions, busy, errors, generalError, tr, clear, submit}
}
