import {computed, ref} from 'vue'
import type {Counterparty} from '@/api/gen/counterparty'
import {counterpartyService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {accountFieldValue, accountInputId, inheritedHint, useAccountChoices} from '@/accounts/accountField'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {parentCandidates, UNKNOWN_PARENT_ID, isTopId} from '@/accounts/accountForm'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {counterpartyCode} from './options'

export type CounterpartyFieldName = 'parent' | 'code' | 'name' | 'incomeAccount' | 'writeoffAccount'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, CounterpartyFieldName> = {parent_id: 'parent', code: 'code', name: 'name', income_account_id: 'incomeAccount', writeoff_account_id: 'writeoffAccount'}

export interface CounterpartyFormInit {
  counterparty?: Counterparty
  // Родитель нового контрагента
  parentId?: string
}

/** Ограничение ввода кода: разделитель '~' в сегменте недопустим (остальное проверяет backend). */
export const limitCounterpartyCode = (text: string): string => text.replaceAll('~', '')

// Состояние и отправка формы контрагента (создание, если counterparty не задан); без привязки к компоненту
export function useCounterpartyForm(init: CounterpartyFormInit, items: () => readonly Counterparty[]) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const shell = useShell()
  const edited = init.counterparty
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const candidates = computed(() => parentCandidates(items(), edited?.id))
  const topLabel = computed(() => tr('counterparties.parent.top'))
  const codeOf = (c: Counterparty): string => counterpartyCode(c.full_code, shell.codeSeparator.value)
  const parentOptions = computed<PickerOption[]>(() => [
    {value: topLabel.value, label: topLabel.value},
    ...candidates.value.map((c) => ({value: codeOf(c), label: codeOf(c), detail: c.name})),
  ])

  const initialParentId = edited ? edited.parent_id : (init.parentId ?? '0')
  const initialParent = items().find((c) => c.id === initialParentId)
  const parentText = ref(isTopId(initialParentId) ? topLabel.value : (initialParent ? codeOf(initialParent) : ''))
  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const incomeValue = ref(accountFieldValue(edited?.income_account))
  const writeoffValue = ref(accountFieldValue(edited?.writeoff_account))
  const busy = ref(false)
  const {options: accountChoices, reload: reloadAccounts} = useAccountChoices(() => shell.codeSeparator.value)

  // Выбранный родитель: '0' - верхний уровень; неизвестный текст - UNKNOWN_PARENT_ID
  const parentId = computed(() => {
    const text = parentText.value.trim()
    if (text === '' || text === topLabel.value) return '0'
    const found = candidates.value.find((c) => codeOf(c).toLowerCase() === text.toLowerCase())
    return found ? found.id : UNKNOWN_PARENT_ID
  })
  const parentNode = computed(() => items().find((c) => c.id === parentId.value))

  // Родитель, выбранный в окне справочника (список items уже перечитан)
  function selectParent(id: string): void {
    const found = items().find((c) => c.id === id)
    if (found) parent.value = codeOf(found)
  }

  // Полный код только для чтения: код родителя и сегмент (окончательный полный код назначает backend)
  const fullCode = computed(() => {
    const segment = codeValue.value.trim()
    const parent = parentNode.value
    return parent ? `${codeOf(parent)}${shell.codeSeparator.value}${segment}` : segment
  })

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const parent = editable(parentText, 'parent')
  const code = editable(codeValue, 'code', limitCounterpartyCode)
  const name = editable(nameValue, 'name')
  const incomeAccount = editable(incomeValue, 'incomeAccount')
  const writeoffAccount = editable(writeoffValue, 'writeoffAccount')
  const incomeHint = computed(() => inheritedHint(incomeValue.value, edited?.income_account_effective, shell.codeSeparator.value, (code) => tr('counterparties.income_account.inherited', {code})))
  const writeoffHint = computed(() => inheritedHint(writeoffValue.value, edited?.writeoff_account_effective, shell.codeSeparator.value, (code) => tr('counterparties.writeoff_account.inherited', {code})))

  // id сохраненного контрагента или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {parent_id: parentId.value, code: codeValue.value.trim(), name: nameValue.value.trim(), income_account_id: accountInputId(incomeValue.value),
        writeoff_account_id: accountInputId(writeoffValue.value)}
      const result = edited
        ? await counterpartyService.updateCounterparty({id: edited.id, counterparty: input})
        : await counterpartyService.createCounterparty(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('counterparties')
      return result.violations.length > 0 ? undefined : (result.counterparty?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {parent, code, name, incomeAccount, writeoffAccount, accountChoices, reloadAccounts, incomeHint, writeoffHint, fullCode, parentOptions, busy, errors, generalError, tr, clear, selectParent, submit}
}
