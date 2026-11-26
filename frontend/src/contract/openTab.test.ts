import {beforeEach, describe, expect, it} from 'vitest'
import {useCommands} from '@/commands'
import {useShell} from '@/shell/store'
import {isRestorable} from '@/tabs/restore'
import {useTabs} from '@/tabs/store'
import {contractNewRequest} from './newRequest'
import {CONTRACT_TAB_ID, openContractsTab, openNewContract} from './openTab'

describe('contracts tab', () => {
  beforeEach(() => {
    useTabs().clear()
    contractNewRequest.value = null
  })

  it('opens one closable tab and activates the open one instead of duplicating it', () => {
    openContractsTab()
    openContractsTab()
    const tabs = useTabs()
    expect(tabs.tabs.value.filter((t) => t.id === CONTRACT_TAB_ID)).toHaveLength(1)
    expect(tabs.activeId.value).toBe('contracts')
    expect(tabs.active.value?.closable).toBe(true)
    expect(tabs.active.value?.titleKey).toBe('tabs.contracts')
  })

  it('is registered for restoring at start', () => {
    expect(isRestorable(CONTRACT_TAB_ID)).toBe(true)
  })

  it('posts the creation request together with opening the tab', () => {
    openNewContract()
    expect(useTabs().activeId.value).toBe('contracts')
    expect(contractNewRequest.value).not.toBeNull()
  })

  it('registers the commands: they need an open database and use the menu labels', () => {
    const cmd = useCommands()
    expect(cmd['contracts.open'].labelKey).toBe('menu.operations.contracts')
    expect(cmd['contracts.new'].labelKey).toBe('contract.command.new')
    expect(cmd['salaryAccounts.open'].labelKey).toBe('menu.references.salary_accounts')
    expect(cmd['contracts.open'].enabled.value).toBe(useShell().hasDatabase.value)
  })
})
