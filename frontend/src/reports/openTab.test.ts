import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {effectScope} from 'vue'
import {isRestorable, restoreTabs, snapshotTabs} from '@/tabs/restore'
import {useTabs} from '@/tabs/store'
import {useShell} from '@/shell/store'
import {disposeAccountActivity, useAccountActivity} from './accountActivity'
import {openAccountActivityTab, openIncomeExpenseTab, openItemStocksTab, openTrialBalanceTab} from './openTab'
import {disposeTrialBalance, useTrialBalance} from './trialBalance'

vi.mock('@/api/shell')
vi.mock('@/api/rpc')

const tabs = useTabs()
const last = () => tabs.tabs.value[tabs.tabs.value.length - 1]!
// Номер открытия отчета из суффикса заголовка « (n)»
const seqOf = (suffix: string | undefined): number => Number(/^ \((\d+)\)$/.exec(suffix ?? '')?.[1])

// Состояние экземпляра читается в своей области эффектов (как в компоненте вкладки)
const scope = effectScope()
const activityParams = (id: string) => scope.run(() => useAccountActivity(id))!.params
const trialParams = (id: string) => scope.run(() => useTrialBalance(id))!.params

describe('report tabs', () => {
  beforeEach(() => {
    useShell().dbPath.value = '/x.ledger'
    tabs.clear()
  })
  afterEach(() => tabs.clear())

  it('each open makes a new tab numbered by one counter for all reports', () => {
    openTrialBalanceTab()
    const first = last()
    openTrialBalanceTab()
    const second = last()
    openItemStocksTab()
    const third = last()
    expect(tabs.tabs.value).toHaveLength(3)
    expect(new Set([first.id, second.id, third.id]).size).toBe(3)
    expect(first.titleKey).toBe('tabs.trial_balance')
    expect(second.titleKey).toBe('tabs.trial_balance')
    const n = seqOf(first.titleSuffix)
    expect(n).toBeGreaterThan(0)
    expect([seqOf(second.titleSuffix), seqOf(third.titleSuffix)]).toEqual([n + 1, n + 2])
    expect(first.id).toBe(`trial-balance:${n}`)
    expect(first.props).toEqual({instanceId: first.id})
    expect(tabs.activeId.value).toBe(third.id)
  })

  it('the counter is not reset when the database changes', () => {
    openIncomeExpenseTab()
    const n = seqOf(last().titleSuffix)
    useShell().dbPath.value = '/y.ledger'
    tabs.clear()
    openIncomeExpenseTab()
    expect(seqOf(last().titleSuffix)).toBe(n + 1)
  })

  it('two opens of a report keep independent parameters', () => {
    openAccountActivityTab('7')
    const a = last().id
    openAccountActivityTab('9')
    const b = last().id
    expect(activityParams(a).accountId).toBe('7')
    expect(activityParams(b).accountId).toBe('9')
    activityParams(a).excludeSubaccounts = true
    expect(activityParams(b).excludeSubaccounts).toBe(false)
  })

  it('report tabs are neither saved nor restored', () => {
    openTrialBalanceTab()
    openAccountActivityTab()
    openIncomeExpenseTab()
    const ids = tabs.tabs.value.map((t) => t.id)
    expect(ids.some(isRestorable)).toBe(false)
    expect(snapshotTabs('/x.ledger').ids).toEqual([])
    tabs.clear()
    expect(restoreTabs({db_path: '/x.ledger', ids: [...ids, 'trial-balance', 'account-activity'], active: ids[0]!} as never, '/x.ledger')).toBe(0)
    expect(tabs.tabs.value).toEqual([])
  })

  it('closing a report tab disposes its state', () => {
    openTrialBalanceTab({accountId: '5'})
    const id = last().id
    expect(trialParams(id).accountId).toBe('5')
    tabs.close(id)
    // Состояние закрытого экземпляра забыто: обращение создает новое, с пустыми параметрами
    expect(trialParams(id).accountId).toBe('')

    openAccountActivityTab('7')
    const other = last().id
    tabs.clear()
    expect(activityParams(other).accountId).toBe('')
    disposeTrialBalance(id)
    disposeAccountActivity(other)
  })
})
