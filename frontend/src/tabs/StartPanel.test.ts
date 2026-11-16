import {mount} from '@vue/test-utils'
import {describe, expect, it, vi} from 'vitest'
import {useCommands} from '@/commands'
import {setLanguage} from '@/i18n'
import StartPanel from './StartPanel.vue'

vi.mock('@/api/shell')

describe('StartPanel', () => {
  it('buttons run the same commands as the File menu', async () => {
    setLanguage('en_US')
    const commands = useCommands()
    const open = vi.spyOn(commands['db.open'], 'run').mockImplementation(() => {})
    const create = vi.spyOn(commands['db.create'], 'run').mockImplementation(() => {})
    const w = mount(StartPanel)
    const buttons = w.findAll('button')
    expect(buttons.map((b) => b.text())).toEqual(['Open database', 'Create database'])
    await buttons[0]!.trigger('click')
    await buttons[1]!.trigger('click')
    expect(open).toHaveBeenCalledOnce()
    expect(create).toHaveBeenCalledOnce()
  })
})
