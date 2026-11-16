import {computed, ref} from 'vue'
import type {Account} from '@/api/gen/ledger'
import {accountService} from '@/api/rpc'
import {useDialogs} from '@/dialogs/store'
import {useCollapse} from './collapse'
import {parentOf, visibleAccounts} from './tree'

// Состояние вкладки счетов: список с сервера, выбор, развертывание/свертывание
export function useAccountsList() {
  const dialogs = useDialogs()
  const {collapsed, isCollapsed, setCollapsed, toggle} = useCollapse()

  const accounts = ref<Account[]>([])
  const selectedId = ref('')
  const loading = ref(false)
  const loaded = ref(false)
  let loadSeq = 0

  const rows = computed(() => visibleAccounts(accounts.value, collapsed.value))

  // Перезагрузка сохраняет выбор (если счет остался видимым) и состояние свертывания
  async function reload(): Promise<void> {
    const seq = ++loadSeq
    loading.value = true
    try {
      const resp = await accountService.listAccounts({})
      if (seq !== loadSeq) return
      accounts.value = resp.accounts
      loaded.value = true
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
      case 'Enter':
      case ' ': toggleSelected(); return true
      default: return false
    }
  }

  return {accounts, rows, selectedId, selected, loading, loaded, isCollapsed, toggle, select, reload, onKey}
}
