import {mount} from '@vue/test-utils'
import {beforeEach, describe, expect, it, vi} from 'vitest'
import * as api from '@/api/shell'
import {useShell} from '@/shell/store'
import ToolBar from './ToolBar.vue'

vi.mock('@/api/shell')

describe('ToolBar', () => {
  beforeEach(async () => {
    vi.mocked(api.closeDatabase).mockResolvedValue()
    await useShell().closeDatabase()
  })

  it('кнопка закрытия зависит от наличия базы', async () => {
    const wrapper = mount(ToolBar)
    const close = () => wrapper.findAll('button')[2]!
    expect(wrapper.findAll('button')).toHaveLength(3)
    expect(close().attributes('disabled')).toBeDefined()
    vi.mocked(api.openDatabase).mockResolvedValue('/x.ledger')
    vi.mocked(api.shellState).mockResolvedValue({db_path: '/x.ledger', db_title: 'X', wal: false} as api.ShellStateDto)
    await useShell().openDatabase()
    expect(close().attributes('disabled')).toBeUndefined()
  })
})
