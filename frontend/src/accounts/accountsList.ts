import {computed, ref} from 'vue'
import type {Account, AccountUsage} from '@/api/gen/account'
import type {Violation} from '@/api/gen/common'
import {accountService} from '@/api/rpc'
import {bumpRevision, reloadOnRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {t, translate, useI18n} from '@/i18n'
import {useShell} from '@/shell/store'
import {accountLabel} from './accountDelete'
import {useCollapse} from './collapse'
import {accountMatches, filterNodes, parentOf, visibleAccounts} from './tree'

// Состояние вкладки счетов: список с сервера, выбор, развертывание/свертывание
export function useAccountsList() {
  const dialogs = useDialogs()
  const shell = useShell()
  const {language} = useI18n()
  const {collapsed, isCollapsed, setCollapsed, toggle} = useCollapse()

  const accounts = ref<Account[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  // Текст фильтра (окно выбора счета): непустой - показываются подходящие счета и их предки, свертывание не действует
  const filterText = ref('')
  const rows = computed(() => (filterText.value.trim()
    ? filterNodes(accounts.value, (a) => accountMatches(a, filterText.value))
    : visibleAccounts(accounts.value, collapsed.value)))

  // При смене фильтра выбирается первый подходящий счет, если выбранный скрыт или сам не подходит
  function selectFirstMatch(): void {
    const sel = rows.value.find((a) => a.id === selectedId.value)
    if (sel && accountMatches(sel, filterText.value)) return
    selectedId.value = rows.value.find((a) => accountMatches(a, filterText.value))?.id ?? ''
  }

  // Перезагрузка сохраняет выбор (если счет остался видимым) и состояние свертывания;
  // preferId - выбрать этот счет и развернуть цепочку его родителей (свернутый предок его не скроет)
  const reload = reloadOnRevision(['accounts', 'currencies'], load)

  async function load(preferId?: string): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const resp = await accountService.listAccounts({})
      if (seq !== loadSeq) return
      accounts.value = resp.accounts
      loaded.value = true
      const preferred = preferId === undefined ? undefined : resp.accounts.find((a) => a.id === preferId)
      if (preferred) {
        for (let p = parentOf(resp.accounts, preferred); p; p = parentOf(resp.accounts, p)) setCollapsed(p.id, false)
        selectedId.value = preferred.id
      } else if (preferId !== undefined) {
        selectedId.value = ''
      }
      if (!rows.value.some((a) => a.id === selectedId.value)) selectedId.value = ''
    } catch (err) {
      if (seq === loadSeq) dialogs.showError(err)
    } finally {
      if (seq === loadSeq) loading.value = false
    }
  }

  const select = (id: string): void => {
    selectedId.value = id
  }

  const selected = computed(() => rows.value.find((a) => a.id === selectedId.value))

  const violationText = (v: Violation): string => {
    const text = translate(language.value, v.key, v.params)
    return text === v.key ? v.message : text
  }

  // Удаление используемого счета: открыт диалог с переносом на целевой счет; null - закрыт
  const deleting = ref<{account: Account; usage: AccountUsage} | null>(null)

  // Удаляет выбранный счет. Счет без ссылок и субсчетов удаляется после подтверждения, затем выбирается следующая строка,
  // а если ее нет - предыдущая; иначе открывается диалог удаления с переносом (deleting). Нарушения показываются сообщением; список перечитывается в любом случае
  async function removeSelected(): Promise<void> {
    const account = selected.value
    if (!account) return
    const index = rows.value.findIndex((a) => a.id === account.id)
    let usage: AccountUsage
    try {
      usage = await accountService.getAccountUsage({id: account.id})
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (usage.needs_target) {
      deleting.value = {account, usage}
      return
    }
    const label = accountLabel(account, shell.codeSeparator.value)
    const ok = await dialogs.askConfirm(t('dialog.account_delete.title'), t('dialog.account_delete.text', {account: label}), t('dialog.delete'))
    if (!ok) return
    let violations: Violation[]
    try {
      violations = (await accountService.deleteAccount({id: account.id, target_account_id: '0'})).violations
    } catch (err) {
      dialogs.showError(err)
      return
    }
    if (violations.length > 0) {
      dialogs.showMessage(t('dialog.account_delete.error_title'), violations.map(violationText).join('\n'))
      await reload()
      return
    }
    bumpRevision('accounts')
    const neighbour = rows.value[index + 1] ?? rows.value[index - 1]
    await reload(neighbour?.id ?? '')
  }

  // Диалог удаления с переносом завершился удалением: выбирается целевой счет
  async function onDeleted(targetId: string): Promise<void> {
    deleting.value = null
    await reload(targetId)
  }

  function move(delta: number): void {
    if (rows.value.length === 0) return
    const index = rows.value.findIndex((a) => a.id === selectedId.value)
    const next = index < 0 ? (delta > 0 ? 0 : rows.value.length - 1) : Math.min(Math.max(index + delta, 0), rows.value.length - 1)
    selectedId.value = rows.value[next]!.id
  }

  function toggleSelected(): void {
    const a = selected.value
    if (a?.has_children) toggle(a.id)
  }

  // Влево: свернуть развернутый счет, иначе перейти к родителю
  function collapseOrParent(): void {
    const a = selected.value
    if (!a) return
    if (a.has_children && !isCollapsed(a.id)) {
      setCollapsed(a.id, true)
      return
    }
    const parent = parentOf(accounts.value, a)
    if (parent) selectedId.value = parent.id
  }

  // Вправо: развернуть свернутый счет
  function expand(): void {
    const a = selected.value
    if (a?.has_children) setCollapsed(a.id, false)
  }

  // Возвращает true, если клавиша обработана
  function onKey(key: string): boolean {
    switch (key) {
      case 'ArrowDown': move(1); return true
      case 'ArrowUp': move(-1); return true
      case 'ArrowLeft': collapseOrParent(); return true
      case 'ArrowRight': expand(); return true
      // Enter не обрабатывается: во вкладке он открывает редактор, в окне выбора - выбирает счет
      case ' ': toggleSelected(); return true
      default: return false
    }
  }

  return {accounts, rows, filterText, selectedId, selected, loading, loaded, isCollapsed, toggle, select, selectFirstMatch, reload, removeSelected, deleting, onDeleted, onKey}
}
