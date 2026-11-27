import {afterEach, describe, expect, it, vi} from 'vitest'
import {effectScope, nextTick} from 'vue'
import {bumpRevision, reloadOnRevision, resetRevisions, revisionOf} from './revisions'

describe('reference revisions', () => {
  afterEach(() => resetRevisions())

  it('bumps only the given kinds', () => {
    bumpRevision('counterparties', 'units')
    expect(revisionOf('counterparties')).toBe(1)
    expect(revisionOf('units')).toBe(1)
    expect(revisionOf('items')).toBe(0)
  })

  it('reloads a subscribed list when its revision changes', async () => {
    const load = vi.fn()
    const scope = effectScope()
    scope.run(() => reloadOnRevision(['items', 'units'], load))
    bumpRevision('locations')
    await nextTick()
    expect(load).not.toHaveBeenCalled()
    bumpRevision('units')
    await nextTick()
    expect(load).toHaveBeenCalledTimes(1)
    expect(load).toHaveBeenCalledWith(undefined)
    scope.stop()
  })

  it('coalesces several bumps into one reload', async () => {
    const load = vi.fn()
    const scope = effectScope()
    scope.run(() => reloadOnRevision('counterparties', load))
    bumpRevision('counterparties')
    bumpRevision('counterparties')
    await nextTick()
    expect(load).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('skips the revision reload when the list was already reloaded after the change', async () => {
    const load = vi.fn()
    const scope = effectScope()
    const reload = scope.run(() => reloadOnRevision<string, void>('units', load))!
    // Окно само перечитывает список после сохранения и выбирает новую запись
    bumpRevision('units')
    reload('42')
    await nextTick()
    expect(load).toHaveBeenCalledTimes(1)
    expect(load).toHaveBeenCalledWith('42')
    scope.stop()
  })

  it('stops reloading after the owner scope is disposed', async () => {
    const load = vi.fn()
    const scope = effectScope()
    scope.run(() => reloadOnRevision('accounts', load))
    scope.stop()
    bumpRevision('accounts')
    await nextTick()
    expect(load).not.toHaveBeenCalled()
  })
})
