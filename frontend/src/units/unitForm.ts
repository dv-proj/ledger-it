import {computed, ref} from 'vue'
import type {Unit} from '@/api/gen/unit'
import {unitService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'

export type UnitFieldName = 'code' | 'name' | 'denom'

export const DEFAULT_UNIT_DENOM = 1
// Точность хранится в int32: не более 10 цифр (допустимость значения проверяет backend)
export const UNIT_DENOM_MAX_LENGTH = 10

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, UnitFieldName> = {code: 'code', name: 'name', denom: 'denom'}

/** Ограничение ввода точности: только цифры, не длиннее UNIT_DENOM_MAX_LENGTH. */
export const limitUnitDenom = (text: string): string => text.replace(/\D/g, '').slice(0, UNIT_DENOM_MAX_LENGTH)

// Состояние и отправка формы единицы измерения (создание, если unit не задана); без привязки к компоненту
export function useUnitForm(edited: Unit | undefined) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const denomValue = ref(String(edited?.denom ?? DEFAULT_UNIT_DENOM))
  const busy = ref(false)

  // Код и точность используемой единицы менять нельзя (правило backend; здесь только удобство)
  const locked = computed(() => !!edited?.used)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const code = editable(codeValue, 'code')
  const name = editable(nameValue, 'name')
  const denom = editable(denomValue, 'denom', limitUnitDenom)

  // id сохраненной единицы или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      // Пустая точность уходит как 0: backend ответит нарушением error.unit_denom_invalid
      const input = {code: codeValue.value.trim(), name: nameValue.value.trim(), denom: Number(denomValue.value || '0')}
      const result = edited
        ? await unitService.updateUnit({id: edited.id, unit: input})
        : await unitService.createUnit(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('units')
      return result.violations.length > 0 ? undefined : (result.unit?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {code, name, denom, locked, busy, errors, generalError, tr, clear, submit}
}
