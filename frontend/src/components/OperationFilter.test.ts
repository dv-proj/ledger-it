import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import OperationFilter from './OperationFilter.vue'

const operations = [{id: 'purch', label: 'Purchase'}, {id: 'sales', label: 'Sale'}]

describe('OperationFilter', () => {
  it('shows "Any" for an empty selection and the labels of the selected types otherwise', async () => {
    setLanguage('en_US')
    const w = mount(OperationFilter, {props: {modelValue: [], operations, 'data-test': 'operation-filter'}})
    expect(w.find('[data-test=operation-filter]').text()).toContain('Any')
    await w.setProps({modelValue: ['purch', 'sales']})
    expect(w.find('[data-test=operation-filter]').text()).toContain('Purchase, Sale')
  })

  it('emits the selected ids when the checkboxes are toggled', async () => {
    setLanguage('en_US')
    const w = mount(OperationFilter, {props: {modelValue: ['purch'], operations, 'data-test': 'operation-filter'}, attachTo: document.body})
    await w.find('[data-test=operation-filter]').trigger('click')
    await w.find('[data-test=operation-sales]').setValue(true)
    expect(w.emitted('update:modelValue')).toEqual([[['purch', 'sales']]])
    await w.find('[data-test=operation-purch]').setValue(false)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([[]])
    w.unmount()
  })
})
