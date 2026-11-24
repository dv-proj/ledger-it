import {mount} from '@vue/test-utils'
import {describe, expect, it} from 'vitest'
import AmountInput from './AmountInput.vue'

const typed = async (props: {signed?: boolean}, text: string): Promise<string> => {
  const w = mount(AmountInput, {props: {modelValue: '', digits: 2, separator: ',', ...props}})
  await w.find('input').setValue(text)
  return (w.find('input').element as HTMLInputElement).value
}

describe('AmountInput', () => {
  it('limits the input to digits and the fraction digits, dropping the minus', async () => {
    expect(await typed({}, '-12,345x')).toBe('12,34')
  })

  it('keeps a leading minus when signed', async () => {
    expect(await typed({signed: true}, '-12,345x')).toBe('-12,34')
    expect(await typed({signed: true}, '-')).toBe('-')
    expect(await typed({signed: true}, '1-2')).toBe('12')
  })
})
