import {computed, ref} from 'vue'
import type {Account, AccountUsage} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import {accountService} from '@/api/rpc'
import {accountOptions} from '@/batches/accounts'
import {bumpRevision} from '@/catalog/revisions'
import {violationText} from '@/catalog/violationText'
import type {PickerOption} from '@/components/PickerSelect.vue'
import {useDialogs} from '@/dialogs/store'
import type {ViolationItem} from '@/docform/violationReport'
import {type MessageKey, useI18n} from '@/i18n'
import {fullCodeText} from '@/items/groupOptions'
import {useShell} from '@/shell/store'
import {accountInputId} from './accountField'

// Поле целевого счета в нарушениях DeleteAccount
export const TARGET_FIELD = 'target_account_id'

/** Подпись счета: полный код через разделитель БД и название. */
export const accountLabel = (a: Account, separator: string): string =>
  [fullCodeText(a.full_code || a.code, separator), a.name].filter(Boolean).join(' ')

/** id счета и всех его потомков (порядок сервера: родитель раньше потомков). */
export function subtreeIds(accounts: readonly Account[], id: string): Set<string> {
  const ids = new Set([id])
  for (const a of accounts) if (ids.has(a.parent_id)) ids.add(a.id)
  return ids
}

/**
 * Варианты целевого счета: того же вида и валюты, кроме удаляемого и его потомков; при postable - без виртуальных и торговых.
 * Предварительный фильтр: правила проверяет backend.
 */
export function targetChoices(accounts: readonly Account[], deleted: Account, postable: boolean, separator: string): PickerOption[] {
  const excluded = subtreeIds(accounts, deleted.id)
  const options = accountOptions(accounts, separator)
  return accounts.flatMap((a, i) => {
    const o = options[i]!
    const fits = !excluded.has(a.id) && a.kind_id === deleted.kind_id && a.currency?.id === deleted.currency?.id
      && !(postable && (a.is_virtual || a.is_trading))
    return fits ? [{value: a.id, level: o.level, label: o.code, detail: a.name}] : []
  })
}

/** Строка сводки использования: переведенная подпись и число. */
export interface UsageRow {
  key: string
  label: string
  count: string
}

/**
 * Состояние диалога удаления используемого счета: сводка использования, предупреждения, целевой счет и нарушения backend.
 * submit удаляет счет с переносом на целевой; результат - id целевого счета или undefined (нарушения, ошибка).
 */
export function useAccountDeleteForm(props: {account: Account; usage: AccountUsage; accounts: readonly Account[]}) {
  const dialogs = useDialogs()
  const shell = useShell()
  const {t} = useI18n()

  // Целевой счет; '' - не выбран
  const target = ref('')
  const busy = ref(false)
  // Нарушения последнего ответа backend; новый массив после каждого ответа
  const violations = ref<readonly Violation[]>([])

  const label = computed(() => accountLabel(props.account, shell.codeSeparator.value))
  const usageRows = computed<UsageRow[]>(() => props.usage.items.map((x) => ({key: x.label_key, label: t(x.label_key as MessageKey), count: x.count})))
  const warnings = computed(() => props.usage.warnings.map(violationText))
  const choices = computed(() => targetChoices(props.accounts, props.account, props.usage.needs_postable_target, shell.codeSeparator.value))

  // Места нарушений: поле целевого счета и общие
  const violationItems = computed<ViolationItem[]>(() => violations.value.map((v) =>
    v.field === TARGET_FIELD ? {text: violationText(v), field: v.field} : {text: violationText(v)}))
  const targetError = computed(() => violationItems.value.filter((x) => x.field === TARGET_FIELD).map((x) => x.text).join(' '))
  const generalErrors = computed(() => violationItems.value.filter((x) => x.field === undefined).map((x) => x.text))

  // Подтверждение удаления; предупреждения (закрытый период) повторяются в тексте
  function confirm(): Promise<boolean> {
    const to = props.accounts.find((a) => a.id === target.value)
    let message = t('dialog.account_delete.confirm_text', {account: label.value, target: to ? accountLabel(to, shell.codeSeparator.value) : ''})
    if (warnings.value.length > 0) message += '\n\n' + warnings.value.map((w) => '• ' + w).join('\n')
    return dialogs.askConfirm(t('dialog.account_delete.title'), message, t('dialog.delete'))
  }

  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const res = await accountService.deleteAccount({id: props.account.id, target_account_id: accountInputId(target.value)})
      if (res.violations.length > 0) {
        violations.value = res.violations
        return undefined
      }
      // Ссылки удаляемого счета перенесены: счета перечитываются и в справочниках, которые их показывают
      bumpRevision('accounts', 'analyticSets', 'itemGroups', 'salaryAccounts')
      return target.value
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {target, busy, violations, violationItems, label, usageRows, warnings, choices, targetError, generalErrors, confirm, submit}
}
