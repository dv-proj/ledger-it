import {computed, ref, type WritableComputedRef} from 'vue'
import type {Violation} from '@/api/gen/ledger'
import {translate} from '@/i18n'

// Нарушения от backend, привязанные к полям формы: общий механизм диалогов создания БД и настроек.
// map - соответствие поля нарушения (backend) полю формы; language - язык сообщений.
export function useViolations<F extends string>(map: Record<string, F>, language: () => string) {
  // Нарушения, полученные от backend; локализуются при выводе
  const violations = ref<Violation[]>([])

  const fieldOf = (v: Violation): F | undefined => map[v.field]

  // Правка поля снимает его ошибки
  function clear(field: F): void {
    violations.value = violations.value.filter((v) => fieldOf(v) !== field)
  }

  // Поле ввода, сбрасывающее свои ошибки при правке
  function editable<T>(source: { value: T }, field: F, prepare: (v: T) => T = (v) => v): WritableComputedRef<T> {
    return computed({
      get: () => source.value,
      set(value: T) {
        source.value = prepare(value)
        clear(field)
      },
    })
  }

  const text = (v: Violation): string => {
    const res = translate(language(), v.key, v.params)
    return res === v.key ? v.message : res
  }

  // Ошибки полей на языке диалога
  const errors = computed(() => {
    const e: Partial<Record<F, string>> = {}
    for (const v of violations.value) {
      const f = fieldOf(v)
      if (f && !e[f]) e[f] = text(v)
    }
    return e
  })

  // Нарушения неизвестных полей
  const generalError = computed(() =>
    violations.value.filter((v) => !fieldOf(v)).map(text).join(' '))

  return {violations, clear, editable, errors, generalError}
}
