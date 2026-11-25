import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
import {setLanguage} from '@/i18n'
import NumberFilter from './NumberFilter.vue'

describe('NumberFilter', () => {
  it('shows the localized label and the value and emits input changes', async () => {
    setLanguage('ru_RU')
    const w = mount(NumberFilter, {props: {modelValue: '12'}})
    expect(w.text()).toBe('Номер')
    const input = w.find('[data-test=number-filter]')
    expect((input.element as HTMLInputElement).value).toBe('12')
    await input.setValue('345')
    expect(w.emitted('update:modelValue')).toEqual([['345']])
    setLanguage('en_US')
    await w.vm.$nextTick()
    expect(w.text()).toBe('Number')
  })
})
