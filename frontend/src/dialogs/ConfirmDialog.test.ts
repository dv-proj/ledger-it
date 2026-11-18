import {mount} from '@vue/test-utils'
import {describe, expect, it, vi} from 'vitest'
import {setLanguage} from '@/i18n'
import ConfirmDialog from './ConfirmDialog.vue'

vi.mock('@/api/shell')

describe('ConfirmDialog', () => {
  const mountDialog = () => {
    setLanguage('en_US')
    return mount(ConfirmDialog, {props: {title: 'Sure?', text: 'Delete it?', confirmLabel: 'Delete'}, attachTo: document.body})
  }

  it('answers true on the confirm button', async () => {
    const w = mountDialog()
    expect(w.findAll('footer button').map((b) => b.text())).toEqual(['Delete', 'Cancel'])
    await w.findAll('footer button')[0]!.trigger('click')
    expect(w.emitted('answer')).toEqual([[true]])
    w.unmount()
  })

  it('answers false on Cancel, Escape and the title close button', async () => {
    const w = mountDialog()
    await w.findAll('footer button')[1]!.trigger('click')
    await w.find('.overlay').trigger('keydown', {key: 'Escape'})
    await w.find('.dialog-x').trigger('click')
    expect(w.emitted('answer')).toEqual([[false], [false], [false]])
    w.unmount()
  })
})
