import type {DOMWrapper} from '@vue/test-utils'
import {nextTick} from 'vue'

// Помощники тестов PickerSelect. Окно выбора выводится в body (не внутри поля), поэтому его нужно открыть
// (клик по полю), а читать - по aria-controls поля.

/** Открывает окно выбора кликом по полю. */
export async function openPicker(field: DOMWrapper<Element>): Promise<void> {
  if (field.attributes('aria-expanded') !== 'true') await field.trigger('click')
  await nextTick()
}

/** Окно выбора, открытое сейчас. */
export const popupEl = (): HTMLElement | null => document.body.querySelector<HTMLElement>('.picker-popup')

/** Подписи вариантов открытого окна (подпись и пояснение подряд). */
export function pickerOptions(): string[] {
  return [...document.body.querySelectorAll('.picker-popup li[role=option]')].map((e) => (e.textContent ?? '').trim())
}

/** Значения (data-value) вариантов открытого окна. */
export function pickerValues(): string[] {
  return [...document.body.querySelectorAll('.picker-popup li[role=option]')].map((e) => e.getAttribute('data-value') ?? '')
}

/** Выбирает вариант по значению: открывает окно, если оно закрыто. */
export async function choose(field: DOMWrapper<Element>, value: string): Promise<void> {
  await openPicker(field)
  const li = [...document.body.querySelectorAll<HTMLElement>('.picker-popup li[role=option]')].find((e) => e.getAttribute('data-value') === value)
  if (!li) throw new Error(`Picker option "${value}" not found`)
  li.click()
  await nextTick()
}

/** Нажимает кнопку "..." открытого окна выбора. */
export async function pressBrowse(field: DOMWrapper<Element>): Promise<void> {
  await openPicker(field)
  const button = document.body.querySelector<HTMLButtonElement>('.picker-popup .picker-browse')
  if (!button) throw new Error('Picker browse button not found')
  button.click()
  await nextTick()
}

/** Подпись выбранного варианта в закрытом поле (без пояснения). */
export const pickerLabel = (field: DOMWrapper<Element>): string => (field.element.querySelector('.picker-label')?.textContent ?? '').trim()

/** Выбирает вариант по значению на вкладке источника (режим «источники»): открывает окно, переключает вкладку; index - какой по счету из вариантов с этим значением. */
export async function chooseFrom(field: DOMWrapper<Element>, sourceId: string, value: string, index = 0): Promise<void> {
  await openPicker(field)
  document.body.querySelector<HTMLButtonElement>(`.picker-popup [data-test=picker-source-${sourceId}]`)?.click()
  await nextTick()
  const found = [...document.body.querySelectorAll<HTMLElement>('.picker-popup li[role=option]')].filter((e) => e.getAttribute('data-value') === value)
  const li = found[index]
  if (!li) throw new Error(`Picker option "${value}" not found in source "${sourceId}"`)
  li.click()
  await nextTick()
}
