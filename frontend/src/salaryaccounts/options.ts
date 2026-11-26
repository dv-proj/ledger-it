import type {PickerOption} from '@/components/PickerSelect.vue'
import type {SalaryAccount} from '@/api/gen/contract_salary_account'
import {SalaryDirection} from '@/api/gen/contract_salary_account'
import {t} from '@/i18n'

/** Подпись направления вида: начисление или удержание; неопределенное направление - пустая строка. */
export function directionLabel(direction: SalaryDirection): string {
  if (direction === SalaryDirection.SALARY_DIRECTION_ACCRUAL) return t('salary.direction.accrual')
  if (direction === SalaryDirection.SALARY_DIRECTION_DEDUCTION) return t('salary.direction.deduction')
  return ''
}

/** Варианты выбора вида начисления/удержания: подпись - название, пояснение - направление; порядок сервера сохраняется. */
export const salaryAccountChoices = (items: readonly SalaryAccount[]): PickerOption[] =>
  items.map((s) => ({value: s.id, label: s.name, detail: directionLabel(s.direction)}))
