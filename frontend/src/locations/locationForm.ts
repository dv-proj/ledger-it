import {ref} from 'vue'
import type {Location} from '@/api/gen/location'
import {locationService} from '@/api/rpc'
import {bumpRevision} from '@/catalog/revisions'
import {useDialogs} from '@/dialogs/store'
import {useViolations} from '@/dialogs/violations'
import {type MessageParams, translate, useI18n} from '@/i18n'

export type LocationFieldName = 'code' | 'name'

// Соответствие поля нарушения (backend) полю формы
const FIELD_MAP: Record<string, LocationFieldName> = {code: 'code', name: 'name'}

/** Ограничение ввода кода: разделитель '~' недопустим (остальное проверяет backend). */
export const limitLocationCode = (text: string): string => text.replaceAll('~', '')

// Состояние и отправка формы места хранения (создание, если location не задано); без привязки к компоненту
export function useLocationForm(edited: Location | undefined) {
  const {language} = useI18n()
  const dialogs = useDialogs()
  const tr = (key: string, params?: MessageParams): string => translate(language.value, key, params)

  const codeValue = ref(edited?.code ?? '')
  const nameValue = ref(edited?.name ?? '')
  const busy = ref(false)

  const {clear, editable, errors, generalError, violations} = useViolations(FIELD_MAP, () => language.value)
  const code = editable(codeValue, 'code', limitLocationCode)
  const name = editable(nameValue, 'name')

  // id сохраненного места или undefined (нарушения показаны у полей либо показана ошибка)
  async function submit(): Promise<string | undefined> {
    if (busy.value) return undefined
    busy.value = true
    try {
      const input = {code: codeValue.value.trim(), name: nameValue.value.trim()}
      const result = edited
        ? await locationService.updateLocation({id: edited.id, location: input})
        : await locationService.createLocation(input)
      violations.value = result.violations
      if (result.violations.length === 0) bumpRevision('locations')
      return result.violations.length > 0 ? undefined : (result.location?.id ?? edited?.id)
    } catch (err) {
      dialogs.showError(err)
      return undefined
    } finally {
      busy.value = false
    }
  }

  return {code, name, busy, errors, generalError, tr, clear, submit}
}
