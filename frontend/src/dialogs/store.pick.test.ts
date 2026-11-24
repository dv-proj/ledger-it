import {describe, expect, it} from 'vitest'
import {useDialogs} from './store'

describe('dialogs store: pick requests', () => {
  const dialogs = useDialogs()

  it('resolves with the picked id and removes the request', async () => {
    const result = dialogs.pick('units')
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['units'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '7')
    expect(await result).toBe('7')
    expect(dialogs.pickers.value).toHaveLength(0)
  })

  it('accepts the accounts catalog as a pick kind', async () => {
    const result = dialogs.pick('accounts')
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['accounts'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, '3')
    expect(await result).toBe('3')
  })

  it('resolves with null when closed without a choice', async () => {
    const result = dialogs.pick('currencies')
    dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
    expect(await result).toBeNull()
  })

  it('stacks requests: a window opened from a pick window finishes first', async () => {
    const outer = dialogs.pick('itemGroups')
    const inner = dialogs.pick('units')
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['itemGroups', 'units'])
    dialogs.finishPick(dialogs.pickers.value[1]!.key, 'u')
    expect(await inner).toBe('u')
    expect(dialogs.pickers.value.map((p) => p.kind)).toEqual(['itemGroups'])
    dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
    expect(await outer).toBeNull()
  })

  it('counts as an open dialog and does not touch the normal windows', async () => {
    expect(dialogs.anyOpen()).toBe(false)
    const result = dialogs.pick('locations')
    expect(dialogs.anyOpen()).toBe(true)
    expect(dialogs.locationsOpen.value).toBe(false)
    dialogs.finishPick(dialogs.pickers.value[0]!.key, null)
    await result
    expect(dialogs.anyOpen()).toBe(false)
  })

  it('ignores a repeated finish of the same request', async () => {
    const result = dialogs.pick('units')
    const key = dialogs.pickers.value[0]!.key
    dialogs.finishPick(key, '1')
    dialogs.finishPick(key, '2')
    expect(await result).toBe('1')
  })
})
